from pathlib import Path
from playwright.sync_api import sync_playwright
import json,re
root=Path(__file__).resolve().parent
checks=[]
def check(name,condition):
    checks.append({'name':name,'passed':bool(condition)})
    assert condition,name

def luminance(h):
    a=[int(h[i:i+2],16)/255 for i in (1,3,5)]
    v=[c/12.92 if c<=.04045 else ((c+.055)/1.055)**2.4 for c in a]
    return sum(c*w for c,w in zip(v,(.2126,.7152,.0722)))
def contrast(a,b):
    x,y=sorted([luminance(a),luminance(b)])
    return (y+.05)/(x+.05)
for a,b,limit in [('#F5F5F5','#0D0D0D',4.5),('#B8B8B8','#171717',4.5),('#FF894D','#0D0D0D',4.5),('#FF894D','#171717',4.5),('#171717','#FF6200',4.5),('#171717','#FFFFFF',4.5),('#525252','#F5F5F5',4.5),('#A63D00','#FFFFFF',4.5),('#777777','#0D0D0D',3),('#777777','#FFFFFF',3)]:
    ratio=contrast(a,b);check(f'contraste {a}/{b} {ratio:.2f} >= {limit}',ratio>=limit)
with sync_playwright() as p:
    browser=p.chromium.launch(executable_path='/usr/bin/chromium',args=['--no-sandbox'])
    for width,height in [(1440,1000),(320,900)]:
        page=browser.new_page(viewport={'width':width,'height':height},device_scale_factor=1)
        errors=[];page.on('pageerror',lambda err:errors.append(str(err)))
        page.set_content((root/'overview.html').read_text(), wait_until='load')
        page.wait_for_selector('.capability')
        check(f'{width}: dark default',page.locator('html').get_attribute('data-theme')=='dark')
        check(f'{width}: 10 proposed entries',page.locator('.capability').count()==10)
        check(f'{width}: all status proposed',page.locator('.status').all_text_contents()==['Proposto']*10)
        check(f'{width}: no horizontal overflow dark',page.evaluate('document.documentElement.scrollWidth <= innerWidth'))
        if width==1440:page.screenshot(path=str(root/'preview-dark.png'),full_page=True)
        if width==320:page.screenshot(path=str(root/'preview-mobile.png'),full_page=True)
        page.locator('#query').fill('ocorrências');check(f'{width}: search accent',page.locator('.capability').count()==1)
        page.locator('#query').fill('zzzz');check(f'{width}: empty result',page.get_by_text('Nenhuma capacidade encontrada.').is_visible())
        page.locator('#query').fill('');page.locator('#category').select_option('delivery');check(f'{width}: category',page.locator('.capability code').all_text_contents()==['sylvin change'])
        page.locator('#category').select_option('all');page.locator('#profile').select_option('orders');check(f'{width}: profile command', '--profile orders' in page.locator('#sample').inner_text());check(f'{width}: profile YAML','project_id: orders' in page.locator('#yaml').inner_text())
        page.locator('#theme').click();check(f'{width}: theme light',page.locator('html').get_attribute('data-theme')=='light');check(f'{width}: button state',page.locator('#theme').get_attribute('aria-pressed')=='true');check(f'{width}: no overflow light',page.evaluate('document.documentElement.scrollWidth <= innerWidth'))
        page.locator('#profile').select_option('cnab');page.evaluate('scrollTo(0,0)')
        if width==1440:page.screenshot(path=str(root/'preview-light.png'),full_page=True)
        page.locator('#theme').focus();check(f'{width}: keyboard focus',page.locator('#theme').evaluate('(e)=>document.activeElement===e'))
        page.keyboard.press('Enter');check(f'{width}: keyboard activation',page.locator('html').get_attribute('data-theme')=='dark')
        check(f'{width}: no JS errors',not errors)
        check(f'{width}: anchor destinations',page.evaluate('Array.from(document.querySelectorAll("a")).every(a => !a.getAttribute("href").startsWith("#") || document.getElementById(a.getAttribute("href").slice(1)))'))
        page.close()
    browser.close()
print('UI tests:',len(checks),'/',len(checks))
(root/'preview_results.json').write_text(json.dumps({'scope':'independent static prototype; not DEX or corporate UI','checks':checks,'passed':sum(x['passed'] for x in checks),'total':len(checks)},indent=2,ensure_ascii=False))
