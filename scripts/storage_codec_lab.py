#!/usr/bin/env python3
"""Offline Zstd comparison, no runtime codec change or network."""
import argparse
import ctypes as C
import ctypes.util
import hashlib
import json
import math
import time

MAX_RAW = 128 << 10
MAX_SPLIT = 8 << 20


def load_samples(path):
    groups, hashes = {}, set()
    sets = {'development': [], 'holdout': []}
    totals = dict.fromkeys(sets, 0)
    with open(path, 'rb') as f:
        for i in range(1001):
            line = f.readline((1 << 20) + 1)
            if not line:
                break
            if i == 1000 or len(line) > 1 << 20:
                raise ValueError('input limit')
            row = json.loads(line)
            if not isinstance(row, dict) or set(row) != {'group', 'split', 'body'}:
                raise ValueError('invalid sample')
            group, split, body = row['group'], row['split'], row['body']
            if not isinstance(group, str) or not 1 <= len(group) <= 128 or split not in sets or not isinstance(body, str):
                raise ValueError('invalid sample fields')
            raw = body.encode('utf-8')
            if not 1 <= len(raw) <= MAX_RAW:
                raise ValueError('invalid body length')
            if groups.setdefault(group, split) != split:
                raise ValueError('group leakage')
            digest = hashlib.sha256(raw).digest()
            if digest in hashes:
                raise ValueError('duplicate content across samples')
            hashes.add(digest)
            totals[split] += len(raw)
            if totals[split] > MAX_SPLIT:
                raise ValueError('split byte limit')
            sets[split].append(raw)
    if len(sets['development']) < 32 or len(sets['holdout']) < 16:
        raise ValueError('need >=32 training and >=16 holdout bodies')
    return sets


class Zstd:
    def __init__(self):
        self.lib = C.CDLL(ctypes.util.find_library('zstd') or 'libzstd.so.1')
        P, S, I = C.c_void_p, C.c_size_t, C.c_int
        signatures = {
            'ZSTD_isError': (C.c_uint, [S]), 'ZDICT_isError': (C.c_uint, [S]),
            'ZSTD_compressBound': (S, [S]), 'ZSTD_createCCtx': (P, []),
            'ZSTD_createDCtx': (P, []), 'ZSTD_freeCCtx': (S, [P]), 'ZSTD_freeDCtx': (S, [P]),
            'ZSTD_compress_usingDict': (S, [P, P, S, P, S, P, S, I]),
            'ZSTD_decompress_usingDict': (S, [P, P, S, P, S, P, S]),
            'ZDICT_trainFromBuffer': (S, [P, S, P, C.POINTER(S), C.c_uint]),
            'ZSTD_versionNumber': (C.c_uint, []),
        }
        for name, (ret, args) in signatures.items():
            fn = getattr(self.lib, name)
            fn.restype, fn.argtypes = ret, args

    def train(self, samples):
        joined = b''.join(samples)
        sizes = (C.c_size_t * len(samples))(*(len(x) for x in samples))
        out = C.create_string_buffer(8192)
        n = self.lib.ZDICT_trainFromBuffer(out, len(out), joined, sizes, len(samples))
        if self.lib.ZDICT_isError(n) or not 0 < n <= len(out):
            raise ValueError('dictionary training rejected; provide representative development bodies')
        return out.raw[:n]

    def compare(self, samples, level, dictionary):
        lib = self.lib
        cc, dc = lib.ZSTD_createCCtx(), lib.ZSTD_createDCtx()
        total, enc_ns, dec_ns = 0, 0, 0
        try:
            if not cc or not dc:
                raise ValueError('codec allocation failed')
            for raw in samples:
                frame = C.create_string_buffer(lib.ZSTD_compressBound(len(raw)))
                start = time.perf_counter_ns()
                n = lib.ZSTD_compress_usingDict(cc, frame, len(frame), raw, len(raw), dictionary, len(dictionary), level)
                enc_ns += time.perf_counter_ns() - start
                if lib.ZSTD_isError(n) or n > len(frame):
                    raise ValueError('compression failed')
                body = C.create_string_buffer(len(raw))
                start = time.perf_counter_ns()
                got = lib.ZSTD_decompress_usingDict(dc, body, len(body), frame, n, dictionary, len(dictionary))
                dec_ns += time.perf_counter_ns() - start
                if lib.ZSTD_isError(got) or got != len(raw) or body.raw != raw:
                    raise ValueError('roundtrip failed')
                total += n
        finally:
            if cc:
                lib.ZSTD_freeCCtx(cc)
            if dc:
                lib.ZSTD_freeDCtx(dc)
        return {'level': level, 'dictionary_bytes': len(dictionary), 'frame_bytes': total,
                'total_bytes_including_dictionary': total + len(dictionary),
                'encode_ms': enc_ns / 1e6, 'decode_ms': dec_ns / 1e6}


def run(path):
    samples = load_samples(path)
    codec = Zstd()
    start = time.perf_counter_ns()
    dictionary = codec.train(samples['development'])
    training_ms = (time.perf_counter_ns() - start) / 1e6
    holdout = samples['holdout']
    rows = [codec.compare(holdout, level, d) for level in (1, 3, 6) for d in (b'', dictionary)]
    return {'zstd_version': codec.lib.ZSTD_versionNumber(), 'training_ms': training_ms,
            'development_count': len(samples['development']), 'holdout_count': len(holdout),
            'holdout_raw_bytes': sum(map(len, holdout)), 'profiles': rows,
            'production_approved': False, 'measures_full_corpus_footprint': False}


if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--input', required=True)
    a = p.parse_args()
    try:
        print(json.dumps(run(a.input), indent=2))
    except (ValueError, OSError, TypeError, KeyError):
        raise SystemExit('Codec lab rejected input or failed; inspect local prerequisites.')
