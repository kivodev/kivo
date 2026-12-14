"""Create an offline simulator package from the compiled channel. No live credentials or API calls."""
from pathlib import Path
import json
import argparse
from zipfile import ZipFile, ZIP_DEFLATED

build = Path(__file__).resolve().parents[1] / 'build'
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('screen', nargs='?', default='Detail', choices=[
    'Home', 'Library', 'Lists', 'Search', 'Rows', 'Detail', 'Series', 'Settings', 'Link', 'Server', 'Player'])
screen = parser.parse_args().screen
params = {'id': 'film', 'name': 'Movies', 'kind': 'movies'}
cards = [dict(id=str(i), title=title, kind='movie', images={}, year=2025, available=True)
         for i, title in enumerate(['High Tide', 'Meridian', 'Boreal', 'Pier 12', 'Upstream', 'Last Light', 'The Crossing'])]
film = dict(cards[0], id='film', title='The Long Crossing', durationMs=6840000, libraryId='movies',
            overview='On the last ferry of the season, two old friends finally get a chance to talk about the summer they left home.',
            genres=['Drama', 'Adventure'], similar=cards, listIds=['watchlist'], userState={'positionMs': 2538000},
            versions=[dict(id='original', name='Original', tracks=[dict(type='subtitle', id='en', name='English')])])
seasons = [dict(id=f's{n}', title=f'Season {n}', season=dict(number=n)) for n in (1, 2)]
episodes = {}
for n in (1, 2):
    episodes[f's{n}'] = [
        dict(card, kind='episode', id=f's{n}e{i}', episode=dict(
            seasonNumber=n, number=i, seasonId=f's{n}', seriesId='show', seriesTitle='Northbound'))
        for i, card in enumerate(cards, 1)]
if screen == 'Series':
    screen, params = 'Detail', {'id': 'show'}
elif screen == 'Rows':
    params = {'id': 'set', 'kind': 'collection'}

responses = {
    'works/show': dict(film, id='show', kind='series', title='Northbound',
                       series=dict(seasonCount=2, nextUp=episodes['s2'][2], unplayedCount=10)),
    'works/show/children': dict(items=seasons),
    'collections/set': dict(name='The coastal collection', items=cards),
    'search': dict(works=cards, people=[], collections=[]),
    'lists/watchlist': dict(id='watchlist', name='Watchlist', kind='manual'),
    'lists/watchlist/works': dict(items=cards, total=len(cards)),
    'device-codes': dict(code='ABC123', secret='sample', interval=300, linkUrl='https://example.invalid/link'),
    'works/film': film,
    'lists': dict(items=[dict(id='watchlist', name='Watchlist', builtIn=True, kind='manual', items=cards, workCount=len(cards))]),
    'libraries': dict(items=[dict(id='movies', name='Movies', kind='movies', pinned=True)]),
    'home': dict(rows=[dict(kind='continueWatching', items=[film]), dict(kind='recentlyAdded', library={'id':'movies'}, items=cards)]),
    'works/query': dict(items=cards, total=len(cards)),
    'users/me': dict(admin=False, username='Alex'),
    'server': dict(name='Sample server', version='1.0'),
}
for season, titles in episodes.items():
    responses[f'works/{season}/children'] = dict(items=titles)
    for episode in titles:
        responses['works/' + episode['id']] = dict(film, **episode)
for card in cards:
    responses['works/' + card['id']] = dict(film, **card)

with ZipFile(build / 'kivo-roku.zip') as app, ZipFile(build / 'preview.zip', 'w', ZIP_DEFLATED) as preview:
    for path in app.namelist():
        data = app.read(path)
        if path == 'source/main.brs':
            data = data.replace(b'saved = Kivo_saved()', b'saved = { server: "", serverId: "", token: "", clientId: "preview" }')
        if path == 'components/tasks/ProbeTask.brs':
            data = '''sub init()
    m.top.functionName = "probe"
end sub
sub probe()
    m.top.result = { error: "Offline preview" }
end sub
'''
        if path == 'components/MainScene.brs':
            src = data.decode()
            start = src.index('    if m.global.server')
            end = src.index('    m.global.ObserveField', start)
            arg = json.dumps(params).replace('"', '""')
            data = src[:start] + f'    show("{screen}Screen", ParseJson("{arg}"), true)\n' + src[end:]
        if path == 'components/tasks/ApiTask.brs':
            data = '''sub init()
    m.top.functionName = "work"
end sub

sub work()
    path = m.top.request.path.Mid(8)
    body = ParseJson(ReadAsciiFile("pkg:/preview.json"))[path]
    if body = invalid then body = { items: [] }
    code = 200
    if path = "device-codes" then code = 201
    if path = "plays" then code = 503
    m.top.response = { code: code, body: body }
end sub
'''
        preview.writestr(path, data)
    preview.writestr('preview.json', json.dumps(responses))
