import json
import tempfile
import threading
import unittest
from datetime import datetime, timedelta
from http.server import BaseHTTPRequestHandler, HTTPServer
from unittest import mock

from fraudengine.engine import Engine
from fraudengine.environment import OpinionService
from fraudengine.facts import WatchingEngine, customer_types
from fraudengine.opinion import KINDS, ask, decide, second_opinion
from fraudengine.replay import replay
from fraudengine.trial import same_choice
from fraudsim.simulate import simulate, write

NOON = datetime(2026, 1, 1, 12)


def answers(**changed):
    values = {"passes_through": 0.9, "fits": 0.1, "family": 0.1, "trader": 0.2, "returning": 0.1, **changed}
    return {name: {"type": "noul", "noul": value} for name, value in values.items()}


def paid(txn, source, dest, naira, hours, kind="TRANSFER"):
    return {"txn": txn, "at": NOON + timedelta(hours=hours), "source": source, "dest": dest, "amount": naira * 100,
            "kind": kind, "device": "", "balance": 100_000_000}


class DecideTest(unittest.TestCase):
    def test_sends_only_when_nothing_innocent_explains_it(self):
        send, reasons = decide(answers(), 50)
        self.assertTrue(send)
        self.assertIn("does not look like a family sharing one phone", reasons)
        self.assertEqual(decide({**answers(), "fits": {"type": "refusal"}}, 50), (False, []))
        for changed in ({"passes_through": 0.4}, {"fits": 0.6}, {"family": 0.6}, {"trader": 0.6}, {"returning": 0.6}):
            self.assertEqual(decide(answers(**changed), 50), (False, []))


    def test_two_missing_choices_are_not_the_same_choice(self):
        mule, family, other = ({"type": "choice", "choice": name} for name in ("mule", "family", "other"))
        refused, untyped = {"type": "refusal", "choice": "mule"}, {"choice": "mule"}
        self.assertTrue(same_choice({"kind": mule, "kind_reversed": mule}))
        for first, second in ((mule, family), (other, other), (refused, refused), (untyped, untyped), (mule, untyped)):
            self.assertFalse(same_choice({"kind": first, "kind_reversed": second}))
        self.assertFalse(same_choice({}))


class SnapshotTest(unittest.TestCase):
    def watched(self, opinion=None):
        engine = WatchingEngine({"R": "student"}, opinion)
        engine.on_customer("R", NOON - timedelta(days=900))
        engine.on_paid(paid("1", "X", "R", 50_000, 0))
        engine.on_report("1", NOON + timedelta(hours=1))
        return engine

    def test_describes_the_account_a_day_later_without_the_future_or_any_identifier(self):
        engine = self.watched()
        engine.on_paid(paid("2", "R", "OUT", 45_000, 2))
        self.assertEqual(engine.snapshots, [])
        engine.on_paid(paid("3", "SECRETPAYER", "R", 900_000, 40))
        [snapshot] = engine.snapshots
        self.assertEqual((snapshot.at, snapshot.passed_on), (NOON + timedelta(hours=25), 1))
        self.assertTrue(snapshot.facts["money received in the last 4 days"].startswith("N50,000 from 1 payers"))
        self.assertNotIn("SECRETPAYER", json.dumps(snapshot.facts))
        self.assertNotIn("account_id", json.dumps(snapshot.facts))

    def test_a_description_that_is_due_comes_before_a_listing_or_a_decision(self):
        for later in (lambda engine: engine.on_watchlist("R", NOON + timedelta(hours=40)),
                      lambda engine: engine.decide(paid("2", "R", "OUT", 1_000, 40))):
            engine = self.watched()
            later(engine)
            self.assertEqual([snapshot.at for snapshot in engine.snapshots], [NOON + timedelta(hours=25)])

    def test_an_account_already_sent_to_a_person_is_skipped(self):
        engine = self.watched()
        engine.cases.add("R", NOON + timedelta(hours=3), "RING", "", {"M"})
        engine.on_paid(paid("2", "X", "R", 1_000, 40))
        self.assertEqual(engine.snapshots, [])


    def test_passed_on_money_and_a_yes_send_the_account_to_a_person_early(self):
        engine = self.watched(lambda facts: (True, ["no innocent explanation"]))
        engine.on_paid(paid("2", "R", "OUT", 45_000, 2))
        watched_from = engine.cases.by_account["R"].watched_from
        self.assertEqual(engine.cases.review_queue(), [])
        engine.on_paid(paid("3", "X", "Y", 1_000, 40))
        [case] = engine.cases.review_queue()
        self.assertEqual((case.review_at, case.watched_from), (NOON + timedelta(hours=25), watched_from))
        self.assertIn("no innocent explanation", case.reasons[-1])

    def test_the_model_is_not_asked_when_no_money_was_passed_on(self):
        engine = self.watched(lambda facts: self.fail("asked"))
        engine.on_paid(paid("3", "X", "Y", 1_000, 40))
        self.assertEqual((len(engine.snapshots), engine.cases.review_queue()), (1, []))

    def test_a_no_or_an_unreachable_model_leaves_the_account_watched(self):
        def unreachable(facts):
            with mock.patch("fraudengine.opinion.ask", side_effect=OSError("down")), self.assertLogs(level="WARNING"):
                return second_opinion(OpinionService("KEY"), 50)(facts)
        for opinion in (lambda facts: (False, []), unreachable):
            engine = self.watched(opinion)
            engine.on_paid(paid("2", "R", "OUT", 45_000, 2))
            engine.on_paid(paid("3", "X", "Y", 1_000, 40))
            self.assertEqual(engine.cases.review_queue(), [])

    def test_a_broken_reply_leaves_the_account_watched(self):
        for reply in (None, [], {}, {"answers": None}, {"answers": {"fits": None}}, {"answers": answers(fits=None)},
                      {"answers": answers(fits="0.1")}, {"answers": answers(passes_through=float("nan"))}):
            with self.subTest(reply), mock.patch("fraudengine.opinion.ask", return_value=reply), self.assertLogs(level="WARNING"):
                self.assertEqual(second_opinion(OpinionService("KEY"), 50)({}), (False, []))

    def test_the_second_opinion_never_changes_a_decision(self):
        with tempfile.TemporaryDirectory() as folder:
            write(*simulate(customers=200, days=20, rings=2, takeovers=12, scams=16, inflows=8, seed=5), folder)
            early = WatchingEngine(customer_types(folder), lambda facts: (True, []))
            plain = [(p["txn"], d) for p, d in replay(folder, Engine())]
            self.assertEqual([(p["txn"], d) for p, d in replay(folder, early)], plain)
            self.assertTrue(any("SECOND_OPINION" in case.signs for case in early.cases.by_account.values()))


class AskTest(unittest.TestCase):
    def test_a_redirect_is_not_followed_with_the_key(self):
        seen = []

        class Handler(BaseHTTPRequestHandler):
            def answer(self):
                seen.append(self.path)
                self.rfile.read(int(self.headers.get("Content-Length", 0)))
                self.send_response(302)
                self.send_header("Location", "/elsewhere")
                self.end_headers()

            do_GET = do_POST = answer

            def log_message(self, *_):
                pass

        server = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        with self.assertRaises(OSError):
            ask({}, OpinionService("KEY", f"http://127.0.0.1:{server.server_port}/first", pause=0))
        self.assertEqual(seen, ["/first"])

    def test_sends_the_documented_request_and_retries_when_busy(self):
        seen, replies = [], [429, 200]

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self):
                seen.append((self.headers["Authorization"], json.loads(self.rfile.read(int(self.headers["Content-Length"])))))
                self.send_response(replies.pop(0))
                self.end_headers()
                self.wfile.write(b'{"answers": {}}')

            def log_message(self, *_):
                pass

        server = HTTPServer(("127.0.0.1", 0), Handler)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        reply = ask({"customer type": "student"},
                    OpinionService("KEY", f"http://127.0.0.1:{server.server_port}", pause=0))
        self.assertEqual((reply, len(seen)), ({"answers": {}}, 2))
        key, body = seen[-1]
        self.assertEqual((key, set(body)), ("Bearer KEY", {"model", "state", "questions"}))
        self.assertEqual({q["type"] for q in body["questions"].values()}, {"noul", "choice"})
        self.assertEqual(list(body["questions"]["kind"]["criteria"]), list(KINDS))
        self.assertEqual(list(body["questions"]["kind_reversed"]["criteria"]), list(reversed(KINDS)))
