"""Narrow lexical checks for migration function body delimiters."""
import re


def check_dollar_quotes(body):
    # All untagged $$ occurrences in current migration source are paired.
    # This detects accidentally duplicated/truncated function bodies; it is
    # deliberately not a SQL parser or evidence that PostgreSQL accepts DDL.
    if body.count('$$') % 2:
        raise ValueError('unpaired SQL dollar quote')

    # Detect accidental collapse of a function body delimiter to one dollar.
    if re.search(r'\bAS\s+\$(?=\s|;|$)', body, re.IGNORECASE):
        raise ValueError('invalid single-dollar SQL function delimiter')
