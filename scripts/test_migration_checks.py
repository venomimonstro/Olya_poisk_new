import unittest

from migration_checks import check_dollar_quotes


class TestMigrationChecks(unittest.TestCase):
    def test_valid_pairs(self):
        for body in ('SELECT 1;', 'DO $$ BEGIN NULL; END $$;',
                     'CREATE FUNCTION f() RETURNS void AS $$ BEGIN NULL; END $$ LANGUAGE plpgsql;\nDO $$ BEGIN NULL; END $$;'):
            with self.subTest(body=body):
                check_dollar_quotes(body)

    def test_single_dollar_body(self):
        with self.assertRaisesRegex(ValueError, 'invalid single-dollar'):
            check_dollar_quotes('CREATE FUNCTION f() RETURNS boolean LANGUAGE sql AS $ SELECT true $;')
        check_dollar_quotes('CREATE FUNCTION f() RETURNS boolean LANGUAGE sql AS $payment_ready$ SELECT true $payment_ready$;')

    def test_truncated_or_duplicated_body(self):
        for body in ('DO $$ BEGIN NULL;', 'DO $$ BEGIN NULL; END $$; END $$;'):
            with self.subTest(body=body), self.assertRaisesRegex(ValueError, 'unpaired SQL dollar quote'):
                check_dollar_quotes(body)


if __name__ == '__main__':
    unittest.main()
