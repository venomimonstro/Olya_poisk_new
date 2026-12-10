import io
import pathlib
import tarfile
import tempfile
import unittest
import prepare_category_seeds as p

class CategorySeedTests(unittest.TestCase):
    def test_archive(self):
        cats="1\tWorld/Russian/Бизнес/Недвижимость\t4\n2\tWorld/Russian/Здоровье\t1\n3\tWorld/Russian/Досуг/Казино\t1\n4\tWorld/Russian/Бизнес/Автомобили\t1\n"
        sites=("https://houses.ru/\tДома\tОписание\t1\n"
               "http://www.houses.ru/other\tДубликат\tОписание\t1\n"
               "https://cian.ru/\tАгрегатор\tОписание\t1\n"
               "https://clinic.ru/\tКлиника\tОписание\t2\n"
               "https://casino.ru/\tКазино\tОписание\t3\n"
               "https://auto-shop.ru/\tАвтомобили\tОписание\t4\n")
        with tempfile.TemporaryDirectory() as d:
            root=pathlib.Path(d);archive=root/"test.tar.gz"
            with tarfile.open(archive,"w:gz") as t:
                for name,raw in [("rdf-World-c.tsv",sites),("rdf-World-s.tsv",cats)]:
                    b=raw.encode();info=tarfile.TarInfo(name);info.size=len(b);t.addfile(info,io.BytesIO(b))
            selected=p.prepare(archive,300)
            self.assertEqual(len(selected["realty"]),1)
            self.assertEqual(selected["realty"][0]["origin"],"https://houses.ru")
            self.assertEqual(len(selected["health"]),1)
            self.assertEqual(len(selected["auto"]),1)
            report=p.export(selected,root/"out",300)
            self.assertEqual(report["total"],3)
            self.assertFalse(report["live_verified"])
            self.assertEqual(len((root/"out"/"ALL.txt").read_text().splitlines()),3)
