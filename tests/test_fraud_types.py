import unittest

from fraudengine.fraud_types import Evidence, fraud_scores
from fraudengine.settings import default_settings


def scores(**evidence):
    return {kind: score for kind, (score, _) in fraud_scores(
        Evidence(**{name: [(n, name) for n in points] for name, points in evidence.items()}), default_settings()).items()}


class FraudTypesTest(unittest.TestCase):
    def test_no_evidence_is_no_fraud(self):
        self.assertEqual(scores(), {})

    def test_an_unusual_payment_to_a_suspicious_account_is_a_scam(self):
        self.assertEqual(scores(spending=[15, 20], receiver=[35]), {"SCAM": 70})

    def test_a_phone_sign_makes_the_same_payment_a_takeover(self):
        self.assertEqual(scores(phone=[30], spending=[15, 20]), {"TAKEOVER": 65, "SCAM": 35})

    def test_a_senders_own_record_counts_only_towards_the_mule_score(self):
        self.assertEqual(scores(sender=[30], control=[20], spending=[20]), {"TAKEOVER": 40, "MULE": 50, "SCAM": 20})

    def test_an_unusually_large_amount_says_nothing_about_a_mule(self):
        self.assertEqual(scores(sender=[35], amount=[15], spending=[20]), {"MULE": 55, "SCAM": 35})

    def test_one_sign_of_lost_control_cannot_stop_a_payment_unless_the_graph_agrees(self):
        self.assertEqual(scores(control=[20], spending=[15, 20], amount=[15])["TAKEOVER"], 59)
        self.assertEqual(scores(control=[20, 15], spending=[15, 20])["TAKEOVER"], 70)
        self.assertEqual(scores(control=[20], spending=[20], receiver=[20])["TAKEOVER"], 60)

    def test_scores_stop_at_100(self):
        self.assertEqual(scores(receiver=[55, 30, 25])["SCAM"], 100)

    def test_the_reasons_given_are_only_those_that_counted(self):
        _, hits = fraud_scores(Evidence(sender=[(35, "record")], amount=[(15, "large")]), default_settings())["MULE"]
        self.assertEqual(hits, [(35, "record")])


if __name__ == "__main__":
    unittest.main()
