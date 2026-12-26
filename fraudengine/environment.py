"""What depends on where the engine runs, read from environment variables. An empty variable counts as missing."""
import os
from dataclasses import dataclass, field
from urllib.parse import urlsplit

LOCAL = ("localhost", "127.0.0.1", "::1")


@dataclass(frozen=True)
class OpinionService:
    """How to reach the model that gives second opinions."""
    key: str = field(default="", repr=False)
    url: str = "https://openrouter.ai/api/v1/decisions"
    model: str = "typesafe/jev-1.14"
    timeout: float = 30.0  # seconds
    retries: int = 4
    pause: float = 1.0  # seconds before the first retry, doubled each time


def settings_file():
    return os.environ.get("FRAUD_SETTINGS_FILE") or None


def model_file():
    return os.environ.get("FRAUD_MODEL_FILE") or None


def opinion_service():
    """Read only when second opinions are switched on."""
    default = OpinionService()
    service = OpinionService(os.environ.get("OPENROUTER_API_KEY", ""),
                             os.environ.get("FRAUD_OPINION_URL") or default.url,
                             os.environ.get("FRAUD_OPINION_MODEL") or default.model,
                             _number("FRAUD_OPINION_TIMEOUT", default.timeout, float, 1, 300),
                             _number("FRAUD_OPINION_RETRIES", default.retries, int, 0, 10),
                             _number("FRAUD_OPINION_PAUSE", default.pause, float, 0, 60))
    address = urlsplit(service.url)
    if not address.hostname or not (address.scheme == "https" or address.scheme == "http" and address.hostname in LOCAL):
        raise ValueError("FRAUD_OPINION_URL must start with https://")
    return service


def _number(name, default, kind, low, high):
    text = os.environ.get(name)
    if not text:
        return default
    try:
        value = kind(text)
    except ValueError:
        value = None
    if value is None or not low <= value <= high:
        raise ValueError(f"{name} must be a number from {low} to {high}, not {text!r}")
    return value
