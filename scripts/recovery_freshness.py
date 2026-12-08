"""Reject stale or future exclusion snapshots before isolated replay."""
import datetime as dt

MAX_AGE_SECONDS = 900
MAX_FUTURE_SECONDS = 5


def require_current(observed_at, now=None):
    if not isinstance(observed_at, str) or not 20 <= len(observed_at) <= 64:
        raise ValueError('invalid exclusion timestamp')
    try:
        observed = dt.datetime.fromisoformat(observed_at.replace('Z', '+00:00'))
    except ValueError as exc:
        raise ValueError('invalid exclusion timestamp') from exc
    if observed.tzinfo is None or observed.utcoffset() is None:
        raise ValueError('timezone required')
    now = dt.datetime.now(dt.timezone.utc) if now is None else now
    if now.tzinfo is None or now.utcoffset() is None:
        raise ValueError('timezone required')
    age = (now - observed).total_seconds()
    if not -MAX_FUTURE_SECONDS <= age <= MAX_AGE_SECONDS:
        raise ValueError('fresh exclusion snapshot required')
    return age
