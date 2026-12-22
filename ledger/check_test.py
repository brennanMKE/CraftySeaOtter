"""Test the seed criteria of check.py on both sides of each limit.

    uv run --with pyyaml ledger/check_test.py
"""

import contextlib
import datetime as dt
import io
import tempfile
import unittest
from pathlib import Path

import yaml

import check

CHECKED = dt.date(2026, 12, 21)


def seed(n=0, **fields):
    return {"module": "cli", "repo": f"acme/tool{n}", "repo_id": n + 1, "keywords": ["cli"],
            "license": "MIT", "created": dt.date(2015, 1, 1), "stars": 1000,
            "latest_tag": "v1.0.0", "latest_tag_date": dt.date(2026, 12, 1),
            "archived": False, "fork": False, "source": ["github"], "checked": CHECKED,
            "package": "example.com/tool"} | fields


def dependents(count):
    return {"count": count, "package": "example.com/tool", "source": "ecosyste.ms"}


def problems(*seeds):
    check.errors.clear()
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / "go.yaml"
        path.write_text(yaml.safe_dump({"schema": 1, "ecosystem": "go", "seeds": list(seeds)}))
        with contextlib.redirect_stdout(io.StringIO()):
            check.check_seeds(path, {"cli"}, {"cli": None})
    return list(check.errors)


class SeedCriteria(unittest.TestCase):
    def accepts(self, *seeds):
        self.assertEqual(problems(*seeds), [])

    def refuses(self, text, *seeds):
        got = problems(*seeds)
        self.assertEqual(len(got), 1, got)
        self.assertIn(text, got[0])

    def test_adoption(self):
        self.accepts(seed(stars=1000))
        self.accepts(seed(stars=0, dependents=dependents(100)))
        self.refuses("needs 1000 stars", seed(stars=999, dependents=dependents(99)))

    def test_usual_release_age(self):
        day = dt.date(2025, 12, 21)
        self.accepts(seed(stars=9999, dependents=dependents(999), latest_tag_date=day))
        self.refuses("not in the 12 months", seed(
            stars=9999, dependents=dependents(999), latest_tag_date=day - dt.timedelta(1)))

    def test_widely_used_release_age(self):
        day = dt.date(2023, 12, 21)
        for used in ({"stars": 10000}, {"stars": 0, "dependents": dependents(1000)}):
            self.accepts(seed(latest_tag_date=day, **used))
            self.refuses("not in the 36 months",
                         seed(latest_tag_date=day - dt.timedelta(1), **used))

    def test_wide_use_excuses_nothing_else(self):
        old = {"stars": 50000, "latest_tag_date": dt.date(2024, 6, 1)}
        self.refuses("is archived", seed(archived=True, **old))
        self.refuses("is a fork", seed(fork=True, **old))
        self.refuses("missing license", seed(license="", **old))
        self.accepts(seed(created=dt.date(2025, 12, 21), **old))
        self.refuses("less than 12 months", seed(created=dt.date(2025, 12, 22), **old))
        self.refuses("not in the 36 months",
                     seed(stars=50000, latest_tag_date=CHECKED + dt.timedelta(1)))

    def test_older_releases_come_on_top_of_the_module_limit(self):
        recent = [seed(n) for n in range(10)]
        older = seed(10, stars=10000, latest_tag_date=dt.date(2024, 6, 1))
        self.accepts(*recent, older)
        self.refuses("at most 10", *recent, seed(10))

    def test_leap_day(self):
        self.assertEqual(check.years_before(dt.date(2028, 2, 29), 36), dt.date(2025, 2, 28))


if __name__ == "__main__":
    unittest.main()
