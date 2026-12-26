import tempfile
import unittest
from datetime import datetime
from pathlib import Path

from fraudengine.engine import Engine
from fraudengine.replay import moment, replay


class MomentTest(unittest.TestCase):
    def test_every_time_is_read_as_the_same_moment_in_utc(self):
        for text in ("2026-08-01T00:30:00+01:00", "2026-07-31T23:30:00+00:00", "2026-07-31T23:30:00Z"):
            self.assertEqual(moment(text), datetime(2026, 7, 31, 23, 30))

    def test_a_time_that_could_be_anywhere_is_refused(self):
        with self.assertRaisesRegex(ValueError, "does not say how far it is from UTC"):
            moment("2026-08-01T00:30:00")


class NewAccountTest(unittest.TestCase):
    def test_an_owners_later_accounts_are_not_known_before_they_open(self):
        held = []

        class Watching(Engine):
            def on_paid(self, payment):
                held.append(self.graph.accounts_held("ACC1"))
                super().on_paid(payment)

        with tempfile.TemporaryDirectory() as folder:
            for name, text in {
                "customers": "customer_id,account_id,segment,opened_at,born,bvn\n"
                             "CUS1,ACC1,student,2025-01-01T00:00:00Z,,7\nCUS2,ACC2,student,2026-01-02T00:00:00Z,,7\n",
                "events": "timestamp,customer_id,event_type,device_id,beneficiary\n",
                "fraud_reports": "reported_at,transaction_id\n",
                "transactions": "transaction_id,timestamp,from_account,to_account,amount_kobo,type,channel,device_id,status,sender_balance_before_kobo\n"
                                "1,2026-01-01T00:00:00Z,X,ACC1,100,TRANSFER,INTERBANK,,SUCCESS,\n"
                                "2,2026-01-02T00:00:00Z,X,ACC1,100,TRANSFER,INTERBANK,,SUCCESS,\n",
            }.items():
                (Path(folder) / f"{name}.csv").write_text(text)
            list(replay(folder, Watching()))
        self.assertEqual(held, [1, 2])


if __name__ == "__main__":
    unittest.main()
