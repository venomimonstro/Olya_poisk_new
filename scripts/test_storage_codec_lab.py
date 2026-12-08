import json
import pathlib
import tempfile
import unittest
import storage_codec_lab as lab


class CodecLabTest(unittest.TestCase):
    def test_roundtrip_and_leakage(self):
        with tempfile.TemporaryDirectory() as root:
            path = pathlib.Path(root) / 'sample.jsonl'
            rows = [{'group': f'site-{i//16}', 'split': 'development' if i < 64 else 'holdout',
                     'body': ('Synthetic catalog product details shipping warranty price description ' * 40) + str(i)}
                    for i in range(96)]
            def save():
                path.write_text('\n'.join(map(json.dumps, rows)), encoding='utf-8')
            save()
            result = lab.run(path)
            self.assertEqual(len(result['profiles']), 6)
            self.assertEqual(result['holdout_count'], 32)
            self.assertFalse(result['production_approved'])
            self.assertTrue(all(p['total_bytes_including_dictionary'] == p['frame_bytes'] + p['dictionary_bytes'] for p in result['profiles']))
            rows[-1]['group'] = rows[0]['group']
            save()
            with self.assertRaises(ValueError):
                lab.load_samples(path)
            rows[-1]['group'] = 'new-site'
            rows[-1]['body'] = rows[0]['body']
            save()
            with self.assertRaises(ValueError):
                lab.load_samples(path)


if __name__ == '__main__':
    unittest.main()
