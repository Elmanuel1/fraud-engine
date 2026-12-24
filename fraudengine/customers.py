"""What the bank remembers about each customer as a sender and as a receiver of money."""
from dataclasses import dataclass, field
from datetime import datetime


@dataclass
class Sender:
    new_devices: dict = field(default_factory=dict)
    beneficiaries: dict = field(default_factory=dict)
    password_reset: datetime | None = None
    sim_swapped: datetime | None = None
    limit_raised: datetime | None = None
    loan: tuple | None = None  # (when, amount) of the last one
    payments: int = 0
    total: int = 0


@dataclass
class Receiver:
    opened_at: datetime
    segment: str = ""
    born: datetime | None = None
    payers: set = field(default_factory=set)
    last_payment: datetime | None = None  # in or out
