import concurrent.futures
import json
import unittest

from load_api_multi import Dispatcher, plan


def projects(n=3):
    return [dict(project_id=str(i), origin=f'p{i}.example.org', token=f'oly_{i:016x}.' + 'A'*43,
                 daily_remaining=100000, monthly_remaining=50000) for i in range(n)]


class TestMulti(unittest.TestCase):
    def test_two_hour_plan(self):
        self.assertEqual(plan(projects(), 20, 7200), [48000]*3)
        with self.assertRaises(ValueError): plan(projects(2), 20, 7200)
        self.assertEqual(plan(projects(), 5, 2), [4, 3, 3])

    def test_duplicates_and_limits(self):
        for key in ('project_id', 'origin', 'token'):
            p = projects(); p[1][key] = p[0][key]
            with self.subTest(key=key), self.assertRaises(ValueError): plan(p, 20, 7200)
        p = projects(); p[0]['monthly_remaining'] = 47999
        with self.assertRaises(ValueError): plan(p, 20, 7200)
        with self.assertRaises(ValueError): plan(projects(), 20, 7201)

    def test_concurrent_dispatch(self):
        p = projects()
        def request(host, port, query, *, token, origin):
            i = int(token[4:20], 16)
            self.assertEqual(origin, p[i]['origin'])
            return i != 1, 1, '200' if i != 1 else '429'
        d = Dispatcher(p, plan(p, 10, 3), ['a', 'b'], request)
        with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
            list(pool.map(lambda _: d.request('127.0.0.1', 8082, 'unused'), range(30)))
        self.assertEqual([x['attempted'] for x in d.report()], [10, 10, 10])
        self.assertEqual([x['failed'] for x in d.report()], [0, 10, 0])
        self.assertNotIn('oly_', json.dumps(d.report()))
        with self.assertRaises(ValueError): d.request('127.0.0.1', 8082, 'unused')

    def test_partial_dispatch_and_query_rotation(self):
        p = projects(); seen = []
        def request(host, port, query, *, token, origin):
            seen.append((origin, query)); return True, 1, '200'
        d = Dispatcher(p, plan(p, 5, 2), ['a', 'b'], request)
        for _ in range(5): d.request('127.0.0.1', 8082, 'unused')
        self.assertEqual([x['attempted'] for x in d.report()], [2, 2, 1])
        self.assertEqual([q for _, q in seen], ['a', 'a', 'a', 'b', 'b'])


if __name__ == '__main__': unittest.main()
