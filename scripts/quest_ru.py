"""Build a separate CT0 quest overlay using a private EN → RU text dictionary."""
import argparse
import json
import re
from pathlib import Path

TAG = re.compile(r'(<(?:<\?[^>]*\?>|[^<>])*>)')
PARAM = re.compile(r'%\w+%|\d+')


def localize(page, translations):
    parts = TAG.split(page)
    for i in range(0, len(parts), 2):
        text = parts[i].strip()
        if not text:
            continue
        ru = translations[text]
        if not ru.strip() or '<' in ru or '>' in ru:
            raise ValueError(f'empty translation or injected markup for {text!r}')
        if sorted(PARAM.findall(text)) != sorted(PARAM.findall(ru)):
            raise ValueError(f'changed parameters for {text!r}')
        parts[i] = parts[i].replace(text, ru)
    return ''.join(parts)


def build(source, dictionary, dest):
    translations = json.loads(dictionary.read_text(encoding='utf-8'))
    pages = {}
    for file in sorted(source.glob('Q*/*.htm')):
        try:
            pages[file.relative_to(source)] = localize(file.read_bytes().decode(), translations)
        except (ValueError, KeyError) as err:
            raise ValueError(f'{file}: {err}') from err
    if not pages:
        raise ValueError('no CT0 quest pages')
    dest.mkdir(parents=True, exist_ok=False)
    for path, html in pages.items():
        (dest / path.parent).mkdir(exist_ok=True)
        (dest / path).write_bytes(html.encode())
    print(len(pages), 'pages')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source', type=Path, help='original data/scripts/quests')
    parser.add_argument('dictionary', type=Path, help='quests.ru.json')
    parser.add_argument('dest', type=Path, help='new output directory')
    build(**vars(parser.parse_args()))
