import unittest
from datetime import datetime

from fraudengine.replay import moment


class MomentTest(unittest.TestCase):
    def test_every_time_is_read_as_the_same_moment_in_utc(self):
        for text in ("2026-08-01T00:30:00+01:00", "2026-07-31T23:30:00+00:00", "2026-07-31T23:30:00Z"):
            self.assertEqual(moment(text), datetime(2026, 7, 31, 23, 30))

    def test_a_time_that_could_be_anywhere_is_refused(self):
        with self.assertRaisesRegex(ValueError, "does not say how far it is from UTC"):
            moment("2026-08-01T00:30:00")


if __name__ == "__main__":
    unittest.main()
