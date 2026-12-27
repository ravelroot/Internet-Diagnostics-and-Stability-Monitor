import html
import re
import sys
from pathlib import Path

from playwright.sync_api import sync_playwright
from pypdf import PdfReader

RAIZ = Path(__file__).resolve().parent.parent
FONTE = RAIZ / "docs" / "fonte"
VERSAO = (RAIZ / "VERSION").read_text(encoding="utf-8").strip()
MES = "Dezembro de 2026"
DOCUMENTOS = [
    ("manual.html", "Manual-Sismo.pdf", "Manual técnico", "Instalação, cada tela, como o diagnóstico encontra as causas, correções, relatórios, arquitetura, segurança e solução de problemas."),
    ("banco.html", "Banco-de-Dados-Sismo.pdf", "Arquitetura do banco de dados", "Diagrama de relacionamentos, todas as tabelas com campos, tipos e chaves, regras de consistência, volume, cópias de segurança e como evoluir o banco."),
]


def tabelas():
    sql = "\n".join(p.read_text(encoding="utf-8") for p in sorted((RAIZ / "internal/store/migrations").glob("*.sql")))
    resultado = {}
    for nome, corpo in re.findall(r"CREATE TABLE (\w+) \((.*?)\n\)", sql, re.S):
        campos, regras = [], []
        for linha in re.split(r",\n", corpo):
            linha = " ".join(linha.split())
            if re.match(r"(PRIMARY KEY|UNIQUE|CHECK)\b", linha):
                regras.append(linha)
                continue
            campo, tipo, resto = (linha.split(" ", 2) + [""])[:3]
            campos.append((campo, tipo, resto))
        resultado[nome] = (campos, regras)
    return resultado


def tabela_html(nome, descricoes, estrutura):
    campos, regras = estrutura[nome]
    chaves = {c.strip() for r in regras if r.startswith("PRIMARY KEY") for c in r[r.index("(") + 1 : r.index(")")].split(",")}
    linhas = []
    for campo, tipo, resto in campos:
        chave = []
        if campo in chaves or "PRIMARY KEY" in resto:
            chave.append("PK")
        if referencia := re.search(r"REFERENCES (\w+)", resto):
            chave.append(f"FK {referencia[1]}")
        if "UNIQUE" in resto:
            chave.append("única")
        obrigatorio = "sim" if "NOT NULL" in resto or "PRIMARY KEY" in resto or campo in chaves else "não"
        linhas.append(f"<tr><td><code>{campo}</code></td><td><code>{tipo}</code></td><td>{', '.join(chave)}</td><td>{obrigatorio}</td><td>{descricoes[campo]}</td></tr>")
    return "<table class=\"campos\"><thead><tr><th>Campo</th><th>Tipo</th><th>Chave</th><th>Obrigatório</th><th>O que guarda</th></tr></thead><tbody>" + "".join(linhas) + "</tbody></table>"


def diagrama(estrutura):
    colunas = [["apps", "traffic_samples", "remedy_runs", "settings"], ["sessions", "targets", "ping_samples", "schema_migrations"], ["incidents", "link_samples", "dns_samples", "speed_tests"]]
    estrutura = {**estrutura, "schema_migrations": ([("version", "INTEGER", "PRIMARY KEY"), ("applied_at", "INTEGER", "NOT NULL")], [])}
    largura, altura_linha, topo = 212, 14, 26
    posicao, partes, fim = {}, [], 0
    for c, nomes in enumerate(colunas):
        y = 0
        for nome in nomes:
            altura = topo + altura_linha * len(estrutura[nome][0]) + 6
            posicao[nome] = (c * 264, y, altura)
            y += altura + 30
        fim = max(fim, y - 30)
    ligacoes = [("apps", "traffic_samples"), ("apps", "incidents"), ("sessions", "targets"), ("targets", "ping_samples"), ("sessions", "incidents"), ("sessions", "link_samples"), ("sessions", "dns_samples"), ("sessions", "speed_tests"), ("sessions", "traffic_samples"), ("sessions", "remedy_runs")]
    entrada = {}
    for i, (de, para) in enumerate(ligacoes):
        (xa, ya, ha), (xb, yb, _) = posicao[de], posicao[para]
        entrada[para] = entrada.get(para, 0) + 1
        alvo = yb + 12 + 14 * (entrada[para] - 1)
        if xa == xb:
            meio = xa + largura / 2
            caminho, marca = f"M{meio} {ya + ha}V{yb}", (meio + 5, yb - 5)
        elif de == "apps" and para == "incidents":
            caminho, marca = f"M{xa + largura} {ya + 12}H{xa + largura + 12}V-14H{xb - 12}V{alvo}H{xb}", (xb - 10, alvo - 4)
        elif xb > xa:
            canal = xa + largura + 14 + 6 * (i % 5)
            caminho, marca = f"M{xa + largura} {ya + 34 + 11 * (i % 6)}H{canal}V{alvo}H{xb}", (xb - 10, alvo - 4)
        else:
            canal = xa - 14 - 12 * (i % 3)
            caminho, marca = f"M{xa} {ya + 40 + 14 * (i % 4)}H{canal}V{alvo}H{xb + largura}", (xb + largura + 4, alvo - 4)
        partes.append(f'<path d="{caminho}" fill="none" stroke="#4D4B4B" stroke-width=".8"/><text x="{marca[0]}" y="{marca[1]}" font-size="9" fill="#4D4B4B">N</text>')
    for nome, (x, y, altura) in posicao.items():
        campos, regras = estrutura[nome]
        chaves = " ".join(r for r in regras if r.startswith("PRIMARY KEY"))
        partes.append(f'<rect x="{x}" y="{y}" width="{largura}" height="{altura}" rx="6" fill="#fff" stroke="#BAB7B6"/><path d="M{x} {y + topo - 5}V{y + 6}a6 6 0 0 1 6 -6h{largura - 12}a6 6 0 0 1 6 6v{topo - 11}z"/><text x="{x + 9}" y="{y + 14.5}" font-size="11" font-weight="600" fill="#fff">{nome}</text>')
        for i, (campo, tipo, resto) in enumerate(campos):
            base = y + topo + 7 + i * altura_linha
            selo = "PK" if "PRIMARY KEY" in resto or re.search(rf"\b{campo}\b", chaves) else ""
            selo = " ".join(filter(None, [selo, "FK" if "REFERENCES" in resto else ""]))
            partes.append(f'<text x="{x + 9}" y="{base}" font-size="10.2">{campo}</text><text x="{x + 116}" y="{base}" font-size="8.8" fill="#4D4B4B">{tipo}</text><text x="{x + largura - 8}" y="{base}" font-size="8.8" text-anchor="end" fill="#4D4B4B">{selo}</text>')
    return f'<svg viewBox="-4 -20 {264 * 2 + largura + 8} {fim + 26}" xmlns="http://www.w3.org/2000/svg">{"".join(partes)}</svg>'


def montar(arquivo, titulo, resumo, paginas):
    corpo = (FONTE / arquivo).read_text(encoding="utf-8")
    if arquivo == "banco.html":
        estrutura = tabelas()
        corpo = corpo.replace("{{diagrama}}", diagrama(estrutura))
        blocos = re.findall(r"<dl data-tabela=\"(\w+)\">(.*?)</dl>", corpo, re.S)
        faltam = set(estrutura) - {nome for nome, _ in blocos}
        if faltam:
            sys.exit(f"tabelas sem descrição: {faltam}")
        for nome, lista in blocos:
            descricoes = dict(re.findall(r"<dt>(\w+)</dt><dd>(.*?)</dd>", lista, re.S))
            corpo = re.sub(rf"<dl data-tabela=\"{nome}\">.*?</dl>", lambda _: tabela_html(nome, descricoes, estrutura), corpo, flags=re.S)
    itens, capitulo, secao = [], 0, 0

    def numerar(m):
        nonlocal capitulo, secao
        marca, texto = m[1], m[2]
        if marca == "h1":
            capitulo, secao = capitulo + 1, 0
            ancora = f"c{capitulo}"
            itens.append((ancora, f"{capitulo:02d}", texto, "capitulo"))
            return f'<div class="capitulo-inicio" id="{ancora}"><div class="numero">{capitulo:02d}</div><h1>{texto}</h1></div>'
        secao += 1
        ancora = f"c{capitulo}s{secao}"
        itens.append((ancora, f"{capitulo}.{secao}", texto, "secao"))
        return f'<h2 id="{ancora}"><span>{capitulo}.{secao}</span>{texto}</h2>'

    corpo = re.sub(r"<(h1|h2)>(.*?)</\1>", numerar, corpo, flags=re.S)
    sumario = "".join(f'<a class="{tipo}" href="#{a}"><span>{n}</span><span>{t}</span><span>{paginas.get(a, "")}</span></a>' for a, n, t, tipo in itens)
    logo = re.sub(r'<path fill="#000" d="M0 0h240v240H0z"/>', "", (RAIZ / "ui/img/logo.svg").read_text(encoding="utf-8")).replace('viewBox="0 0 240 240"', 'viewBox="70 70 100 100"')
    return f"""<!DOCTYPE html><html lang="pt-BR"><head><meta charset="utf-8"><title>Sismo, {html.escape(titulo.lower())}</title><link rel="stylesheet" href="estilo.css">
<style>:root{{--documento:"{titulo}";--versao:"{VERSAO}"}}</style></head><body>
<section class="capa">{logo}<div class="titulo">Sismo</div><h2>{titulo}</h2><p>{resumo}</p><div class="rodape"><span>Versão {VERSAO}<br>{MES}</span><span>Copyright (©) 2026 ravelroot</span></div></section>
<nav class="sumario"><h1>Sumário</h1>{sumario}</nav>{corpo}</body></html>"""


def imprimir(pagina, conteudo, destino):
    temporario = FONTE / ".previa.html"
    temporario.write_text(conteudo, encoding="utf-8")
    try:
        pagina.goto(temporario.as_uri())
        pagina.evaluate("document.fonts.ready")
        pagina.pdf(path=str(destino), prefer_css_page_size=True, print_background=True, outline=True, tagged=True)
    finally:
        temporario.unlink()


def main():
    with sync_playwright() as p:
        navegador = p.chromium.launch()
        pagina = navegador.new_page()
        for arquivo, saida, titulo, resumo in DOCUMENTOS:
            destino = RAIZ / saida
            imprimir(pagina, montar(arquivo, titulo, resumo, {}), destino)
            leitor = PdfReader(destino)
            paginas = {nome.lstrip("/"): leitor.get_destination_page_number(d) + 1 for nome, d in leitor.named_destinations.items()}
            imprimir(pagina, montar(arquivo, titulo, resumo, paginas), destino)
            (RAIZ / "docs" / saida).write_bytes(destino.read_bytes())
            print(saida, len(PdfReader(destino).pages), "páginas")
        navegador.close()


if __name__ == "__main__":
    main()
