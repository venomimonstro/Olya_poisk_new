"""Create known runtime directories without weakening existing private paths."""
import os
import stat


def ensure_mode_directory(path, mode):
    if mode not in (0o700, 0o755):
        raise ValueError('unsupported installer directory mode')
    # Caller validates all parent directories before calling.
    try:
        path.mkdir(mode=mode)
    except FileExistsError:
        pass
    else:
        # mkdir applies umask; set intended permissions only for the new dir.
        os.chmod(path, mode)
    st = path.lstat()
    if not stat.S_ISDIR(st.st_mode) or st.st_uid != os.geteuid() or stat.S_IMODE(st.st_mode) != mode:
        raise ValueError('unexpected installer directory mode or owner; inspect existing host')
