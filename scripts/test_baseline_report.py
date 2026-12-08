import copy
import unittest
from baseline_report import combine


def page(after, last, n, missing=0):
    return dict(after=after, apply=False, complete_page=True, publication_changed=False,
                result=dict(last_revision=last, checked=n, published_checked=n,
                            published_matched=n-missing, obsolete_checked=0, missing=missing,
                            mismatched=0, obsolete_present=0, repaired=0, removed=0, changed=0))


class BaselineTests(unittest.TestCase):
    def setUp(self):
        self.db = dict(schema=1, eligible_published=3)
        self.pages = [page(0, 9, 3), page(9, 9, 0)]
        self.storage = dict(schema=1, complete_selected_paths=True,
                            supplied_useful_documents=3, allocated_bytes=15000)

    def test_consistent(self):
        r = combine(self.db, self.pages, self.storage)
        self.assertTrue(r['denominator_consistent'])
        self.assertEqual(r['selected_bytes_per_document'], 5000)
        self.assertFalse(r['production_verified'])

    def test_mismatch(self):
        self.pages[0] = page(0, 9, 3, 1)
        r = combine(self.db, self.pages, self.storage)
        self.assertFalse(r['denominator_consistent'])
        self.assertIsNone(r['selected_bytes_per_document'])

    def test_invalid(self):
        for case in ('no_terminal', 'gap', 'apply', 'bad_count', 'incomplete', 'changed'):
            with self.subTest(case=case):
                pages = copy.deepcopy(self.pages)
                if case == 'no_terminal': pages.pop()
                if case == 'gap': pages[1]['after'] = 8
                if case == 'apply': pages[0]['apply'] = True
                if case == 'bad_count': pages[0]['result']['published_matched'] = 4
                if case == 'incomplete': pages[0]['complete_page'] = False
                if case == 'changed': pages[0]['result']['changed'] = 1
                with self.assertRaises(ValueError):
                    combine(self.db, pages, self.storage)
