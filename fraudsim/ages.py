"""Birth dates, made-up BVNs, and student accounts whose owner finished studying but never upgraded them."""
import random
from datetime import timedelta

YEAR = timedelta(days=365.25)
STUDENT_AGES = (16, 25)
UNKNOWN_BIRTH_DATE = 0.10


class Ages:
    def __init__(self, seed, start, graduates):
        # Its own random numbers, so the same seed still gives the same payments as before ages existed.
        self.rng, self.start, self.graduates = random.Random(f"{seed}-ages"), start, graduates

    def bvn(self):
        return f"BVN{self.rng.randrange(10 ** 11):011d}"

    def draw(self, segment, opened_at):
        """(birth date or None, graduated)"""
        youngest, oldest = STUDENT_AGES
        years_open, graduated = max(0, (self.start - opened_at) / YEAR), False
        if segment != "student":
            age_when_opened = self.rng.uniform(18, 60)
        elif years_open >= 1 and self.rng.random() < self.graduates:
            graduated = True
            age_when_opened = self.rng.uniform(max(youngest, oldest + 1 - years_open), oldest)
        else:
            age_when_opened = self.rng.uniform(youngest, oldest - years_open)
        born = opened_at - age_when_opened * YEAR
        return (None if self.rng.random() < UNKNOWN_BIRTH_DATE else born), graduated
