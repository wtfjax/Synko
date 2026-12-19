"""Build a self-contained, local browser test for the two compiled pages.
Synthetic app events only. Never included in a shipping application.
"""
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
WEB = ROOT / "build/universal"
D = Path(__file__).parent
template = """<!doctype html><html lang="pt-BR"><meta charset="utf-8">
<title>Synko · Verificação da interface</title>
<style>
body{background:#eeeef1;color:#172131;margin:0;font:15px system-ui}
main{margin:auto;max-width:1200px;padding:12px}
nav{display:flex;flex-wrap:wrap;gap:8px;align-items:center;padding-bottom:12px}
button{cursor:pointer;border:1px solid #ccc;background:white;border-radius:12px;padding:9px 12px;font:600 14px system-ui}
button.active{color:white;background:#17191b}
label{color:#59636e;font-weight:600;margin-right:auto}
iframe{display:block;border:0;box-shadow:0 8px 26px #0001;border-radius:22px;background:white;margin:auto}
details{padding:14px}
</style>
<main><nav><label>Synko · Dados de teste</label></nav><output></output><div id='screen'></div></main>
<script>const screens=DATA;JS</script></html>"""
pages = [(WEB/'Synko.html').read_text('utf-8'), (ROOT/'ios/Generated/Synko.html').read_text('utf-8')]
assert all('const universal=true' in p and 'Conectar por IP' in p for p in pages)
data = json.dumps(pages,ensure_ascii=False).replace('<', r'\u003c')
js = (D/'interface.js').read_text(encoding='utf-8')
result = template.replace('JS</script>',js+'</script>').replace('screens=DATA;', 'screens='+data+';')
(WEB/'interface-test.html').write_text(result,encoding='utf-8')
