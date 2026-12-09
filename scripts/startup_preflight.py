"""Non-mutating checks before activating a fresh private installation."""
import socket

CORE_PORTS = (8080, 8090, 9308, 55432)


def check_ports(ports=CORE_PORTS, socket_factory=socket.socket):
    """Detect conflicts on required IPv4 loopback binds, without killing services."""
    busy = []
    for port in ports:
        try:
            with socket_factory(socket.AF_INET, socket.SOCK_STREAM) as sock:
                sock.bind(('127.0.0.1', port))
        except OSError:
            busy.append(port)
    if busy:
        raise ValueError('required local ports unavailable: ' + ', '.join(map(str, busy)))


class StageFailure(ValueError):
    """Public diagnostics contain fixed stage names, not child output."""


def checked_stage(label, run, validate):
    try:
        value = run()
        validate(value)
        return value
    except (OSError, ValueError, TypeError, KeyError, __import__('subprocess').SubprocessError) as exc:
        raise StageFailure('installation stage failed: ' + label) from exc
