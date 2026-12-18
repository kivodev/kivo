"""Create an offline simulator package from the compiled channel. No live credentials or API calls."""
from pathlib import Path
import json
import argparse
from zipfile import ZipFile, ZIP_DEFLATED

build = Path(__file__).resolve().parents[1] / 'build'
parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('screen', nargs='?', default='Detail', choices=[
    'Home', 'Library', 'Lists', 'Search', 'Rows', 'Person', 'Detail', 'Series', 'Settings', 'Link', 'Server', 'Player'])
parser.add_argument('--art', type=Path, help='folder with backdrop.jpg and JPEG posters')
args = parser.parse_args()
screen = args.screen
images = sorted(args.art.glob('*.jpg')) if args.art else []
posters = [image for image in images if image.name != 'backdrop.jpg']
params = {'id': 'film', 'name': 'Movies', 'kind': 'movies'}
cards = [dict(id=str(i), title=title, kind='movie', images={}, year=2025, available=True)
         for i, title in enumerate(['High Tide', 'Meridian', 'Boreal', 'Pier 12', 'Upstream', 'Last Light',
                                   'The Crossing', 'Salt', 'After Midnight', 'North Star', 'Windfall', 'Far Away'])]
for index, card in enumerate(cards):
    if posters:
        card['images']['poster'] = {'id': posters[index % len(posters)].name}
    if args.art and (args.art / 'backdrop.jpg').exists():
        card['images']['backdrop'] = {'id': 'backdrop.jpg'}
film = dict(cards[0], id='film', title='The Long Crossing', durationMs=6840000, libraryId='movies',
            overview='On the last ferry of the season, two old friends finally get a chance to talk about the summer they left home.',
            genres=['Drama', 'Adventure'], similar=cards, listIds=['watchlist'], userState={'positionMs': 2538000},
            rememberSeriesTracks=False, savedSeriesTracks=[],
            versions=[dict(id='original', name='Original', available=True, audioTrackId='main', tracks=[
                dict(type='audio', id='main', name='English · 5.1'),
                dict(type='audio', id='commentary', name='English · Stereo', title='Commentary'),
                dict(type='subtitle', id='en', name='English')])])
seasons = [dict(id=f's{n}', title=f'Season {n}', season=dict(number=n)) for n in (1, 2)]
episodes = {}
for n in (1, 2):
    episodes[f's{n}'] = [
        dict(card, kind='episode', id=f's{n}e{i}', durationMs=2580000,
             images=dict(card['images'], still=card['images'].get('poster')), episode=dict(
            seasonNumber=n, number=i, seasonId=f's{n}', seriesId='show', seriesTitle='Northbound'))
        for i, card in enumerate(cards, 1)]
if screen == 'Series':
    screen, params = 'Detail', {'id': 'show'}
elif screen == 'Person':
    screen, params = 'Rows', {'id': 'actor', 'kind': 'person'}
elif screen == 'Rows':
    params = {'id': 'set', 'kind': 'collection'}

responses = {
    'works/show': dict(film, id='show', kind='series', title='Northbound',
                       series=dict(seasonCount=2, nextUp=episodes['s2'][2], unplayedCount=10)),
    'works/show/children': dict(items=seasons),
    'people/actor': dict(id='actor', name='Nico Reid', works=cards,
                         photo=cards[0]['images'].get('poster'),
                         overview='\n\n'.join(f'Chapter {n}. ' + film['overview'] for n in range(1, 12))),
    'collections/set': dict(name='The coastal collection', images=film['images'], items=cards),
    'search': dict(works=cards[:6], people=[dict(id='actor', name='Nico Reid', role='actor', workCount=12)],
                   collections=[], sections=[dict(kind='person', hasMore=False), dict(kind='movie', hasMore=True)]),
    'search-more': dict(works=cards[6:], people=[], collections=[], sections=[dict(kind='movie', hasMore=False)]),
    'lists/watchlist': dict(id='watchlist', name='Watchlist', kind='manual'),
    'lists/watchlist/works': dict(items=cards, total=len(cards)),
    'device-codes': dict(code='ABC123', secret='sample', pollIntervalSeconds=300, linkUrl='https://example.invalid/link'),
    'works/film': film,
    'lists': dict(items=[dict(id='watchlist', name='Watchlist', builtIn=True, kind='manual', previewWorks=cards, workCount=len(cards))]),
    'libraries': dict(items=[dict(id='movies', name='Movies', kind='movies', pinned=True)]),
    'home': dict(rows=[dict(kind='continueWatching', items=[film, *episodes['s2'][1:3]]),
                       dict(kind='recentlyAdded', library={'id': 'movies'}, items=cards)]),
    'works/query': dict(items=cards, total=len(cards), letters=[dict(letter='H', offset=0), dict(letter='M', offset=1)]),
    'users/me': dict(admin=False, username='Alex', playback=dict(rememberSeriesTracks=True, autoplayNext=True, subtitleMode='forced', bookSpeed=1)),
    'server': dict(name='Sample server', version='0.5.2'),
}
for season, titles in episodes.items():
    responses[f'works/{season}/children'] = dict(items=titles)
    for episode in titles:
        responses['works/' + episode['id']] = dict(film, **episode, rememberSeriesTracks=True, savedSeriesTracks=['subtitle'])
for card in cards:
    responses['works/' + card['id']] = dict(film, **card)

with ZipFile(build / 'kivo-roku.zip') as app, ZipFile(build / 'preview.zip', 'w', ZIP_DEFLATED) as preview:
    for image in images:
        preview.write(image, 'preview/' + image.name)
    for path in app.namelist():
        data = app.read(path)
        if path == 'source/shared/session.brs':
            start = data.index(b'return KivoApi_getImageUrl')
            end = data.index(b'end function', start)
            data = data[:start] + b'return "pkg:/preview/" + image.id\n' + data[end:]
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
            start = src.index('    show("ServerScreen"')
            end = src.index('    m.global.ObserveField', start)
            arg = json.dumps(params).replace('"', '""')
            data = src[:start] + f'    show("{screen}Screen", ParseJson("{arg}"), true)\n' + src[end:]
        if path == 'components/tasks/ApiTask.brs':
            data = '''sub init()
    m.top.functionName = "work"
end sub

sub work()
    path = m.top.request.path.Mid(8)
    if path = "search" and m.top.request.query.kind = "movie" then path = "search-more"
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
