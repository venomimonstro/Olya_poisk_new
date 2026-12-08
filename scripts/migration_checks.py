"""Narrow lexical check for the repository's untagged dollar-quote convention."""


def check_dollar_quotes(body):
    # All untagged $$ occurrences in current migration source are paired.
    # This detects accidentally duplicated/truncated function bodies; it is
    # deliberately not a SQL parser or evidence that PostgreSQL accepts DDL.
    if body.count('$$') % 2:
        raise ValueError('unpaired SQL dollar quote')
