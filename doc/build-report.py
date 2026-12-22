#!/usr/bin/env python3
"""将 doc/设计报告.md 转换为自包含 HTML（图片 base64 内嵌），供浏览器查看或打印 PDF。
用法：python3 doc/build-report.py
输出：doc/设计报告.html
"""
import base64
import mimetypes
import os
import re

import markdown

DOC_DIR = os.path.dirname(os.path.abspath(__file__))
SRC = os.path.join(DOC_DIR, "设计报告.md")
OUT = os.path.join(DOC_DIR, "设计报告.html")


def embed_images(html: str) -> str:
    def repl(m):
        alt, src = m.group(1), m.group(2)
        if src.startswith(("http://", "https://", "data:")):
            return m.group(0)
        path = os.path.join(DOC_DIR, src)
        if not os.path.isfile(path):
            print(f"[warn] 图片不存在: {src}")
            return m.group(0)
        mime = mimetypes.guess_type(path)[0] or "image/png"
        with open(path, "rb") as f:
            b64 = base64.b64encode(f.read()).decode("ascii")
        return f'<img alt="{alt}" src="data:{mime};base64,{b64}" />'

    return re.sub(r'<img alt="([^"]*)" src="([^"]*)"\s*/?>', repl, html)


def main():
    with open(SRC, encoding="utf-8") as f:
        body = f.read()
    md = markdown.Markdown(
        extensions=["tables", "fenced_code", "toc", "sane_lists", "attr_list"],
        extension_configs={"toc": {"title": ""}},
    )
    body_html = md.convert(body)
    body_html = embed_images(body_html)

    css = """
    :root { --ink:#1f2937; --muted:#6b7280; --line:#d8dee9; --accent:#2f6feb; }
    * { box-sizing: border-box; }
    body { margin:0; color:var(--ink); font-family:"Noto Sans CJK SC","Source Han Sans CN","PingFang SC","Microsoft YaHei",sans-serif;
           font-size:11pt; line-height:1.7; background:#fff; }
    .page { max-width: 960px; margin: 0 auto; padding: 32px 40px 60px; }
    h1 { font-size: 24pt; text-align:center; margin: 24px 0 8px; color:#0f172a; }
    h1 + blockquote { text-align:center; margin: 0 auto 28px; max-width: 720px; border:none; background:#f5f8ff;
                      padding: 12px 18px; border-radius:10px; color:var(--muted); font-size:10pt; }
    h1 + blockquote p { margin: 2px 0; }
    h2 { font-size: 17pt; margin-top: 36px; padding-bottom: 6px; border-bottom: 2px solid var(--accent); color:#0f172a; }
    h3 { font-size: 13pt; margin-top: 24px; color:#0f172a; }
    h4 { font-size: 11.5pt; margin-top: 18px; }
    p { margin: 8px 0; }
    a { color: var(--accent); text-decoration: none; }
    ul, ol { padding-left: 1.6em; }
    li { margin: 3px 0; }
    blockquote { margin: 12px 0; padding: 8px 14px; border-left: 4px solid var(--accent); background: #f7f9fc; color:#334155; }
    table { border-collapse: collapse; width: 100%; margin: 12px 0 16px; font-size: 9.5pt; }
    th, td { border: 1px solid var(--line); padding: 6px 8px; text-align: left; vertical-align: top; }
    th { background: #eef3fb; font-weight: 600; }
    tr { page-break-inside: avoid; }
    code { font-family: "JetBrains Mono","DejaVu Sans Mono",monospace; font-size: 9pt; background:#f1f5f9;
           padding: 1px 4px; border-radius: 4px; }
    pre { background:#f8fafc; border:1px solid var(--line); border-radius:8px; padding:10px 12px; overflow:auto; font-size:9pt; }
    pre code { background:none; padding:0; }
    img { display:block; max-width: 100%; height: auto; margin: 14px auto 4px; border:1px solid #e2e8f0;
          border-radius: 6px; background:#fff; }
    p > img { page-break-inside: avoid; }
    em { display:block; text-align:center; color:var(--muted); font-style:normal; font-size:9.5pt; margin: 2px 0 18px; }
    hr { border: none; border-top: 1px solid var(--line); margin: 24px 0; }

    @media print {
      @page { size: A4; margin: 16mm 14mm 16mm 14mm; }
      body { font-size: 10pt; }
      .page { max-width: none; padding: 0; }
      h1 { font-size: 22pt; margin-top: 10mm; }
      h2 { page-break-before: always; }
      h2:first-of-type { page-break-before: avoid; }
      h2, h3, h4 { page-break-after: avoid; }
      img { max-height: 235mm; object-fit: contain; max-width: 100%; }
      table { font-size: 8.8pt; }
      thead { display: table-header-group; }
    }
    """
    html = f"""<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<title>EduCloud 智慧教育资源共享平台设计报告</title>
<style>{css}</style>
</head>
<body><div class="page">
{body_html}
</div></body></html>"""
    with open(OUT, "w", encoding="utf-8") as f:
        f.write(html)
    print(f"generated {os.path.relpath(OUT)}  ({len(html)/1024/1024:.1f} MB)")


if __name__ == "__main__":
    main()
