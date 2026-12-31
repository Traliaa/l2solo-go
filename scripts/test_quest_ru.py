import unittest
from quest_ru import localize


class QuestTranslationTest(unittest.TestCase):
    def test_action_and_spacing(self):
        tag = '<a action="bypass -h Quest Q001 2.htm">'
        self.assertEqual(localize(tag + ' Go\r\n</a>', {'Go': 'Идти'}),
                         tag + ' Идти\r\n</a>')

    def test_nested_parameter(self):
        tag = '<a action="bypass -h quest_accept?quest_id=<?quest_id?>">'
        self.assertEqual(localize(tag + 'Yes</a>', {'Yes': 'Да'}), tag + 'Да</a>')

    def test_invalid_translation(self):
        for value in ['', '<br>', '5 %name%', '2 %other%']:
            with self.assertRaises(ValueError):
                localize('2 %name%', {'2 %name%': value})
        with self.assertRaises(KeyError):
            localize('changed', {})
