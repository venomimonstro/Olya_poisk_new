import unittest
from crawl_performance_profile import profile
class ProfileTests(unittest.TestCase):
    def test_profiles(self):
        self.assertEqual(profile(2048,900,1,15),(120000,12000,125,10,11))
        self.assertEqual(profile(4096,1500,2,15),(250000,25000,100,15,16))
        self.assertEqual(profile(8192,3000,4,30),(400000,40000,100,15,16))
        self.assertEqual(profile(1024,400,1,5),(80000,8000,200,8,9))
    def test_pressure(self):
        for args in ((2048,100,2,20),(8192,2000,4,2)):
            with self.assertRaises(ValueError):profile(*args)
