import unittest
from soak import adjust_pause


class PacingTests(unittest.TestCase):
    def test_growth(self):
        def check(values, pause=0, threshold=64, interval=5):
            samples = [dict(elapsed=i*interval, ide=dict(privateKiB=v*1024))
                       for i,v in enumerate(values)]
            return adjust_pause(samples, threshold, pause)

        self.assertEqual(check([100,150,160,164]), 500)
        self.assertEqual(check([100,200,140,180]), 0)
        self.assertEqual(check([100,150,160,164], threshold=0), 0)
        self.assertEqual(check([100,150,160,164], interval=4), 0)
        self.assertEqual(check([100,150,160]), 0)
        self.assertEqual(check([100,110,112,114], 500), 500)
        self.assertEqual(check([100,110,112,100], 500), 0)


if __name__ == "__main__":
    unittest.main()
