import csv
from html import escape
from pathlib import Path

from common import read_json, write_json

report = read_json("input/summarize/summary.json")
report.update(read_json("input/validate-inventory/validation.json"))
write_json("output/report.json", report)

with Path("output/report.csv").open("w", encoding="utf-8", newline="") as file:
    writer = csv.DictWriter(file, fieldnames=["category", "quantity"])
    writer.writeheader()
    writer.writerows(report["categories"])

category_rows = "".join(
    f"<tr><td>{escape(row['category'])}</td><td>{row['quantity']}</td></tr>"
    for row in report["categories"]
)
low_stock_rows = "".join(
    f"<tr><td>{escape(row['category'])}</td><td>{escape(row['item'])}</td><td>{row['quantity']}</td></tr>"
    for row in report["low_stock_items"]
)
title = escape(report["title"])

Path("output/report.html").write_text(
    f"""<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{title}</title>
<style>
body {{ font: 16px system-ui, sans-serif; max-width: 760px; margin: 3rem auto; padding: 0 1rem; }}
table {{ border-collapse: collapse; width: 100%; margin-bottom: 2rem; }}
th, td {{ text-align: left; padding: .6rem; border-bottom: 1px solid #ccc; }}
</style>
</head>
<body>
<h1>{title}</h1>
<p>Total quantity: {report["total_quantity"]}</p>
<h2>Categories</h2>
<table><thead><tr><th>Category</th><th>Quantity</th></tr></thead><tbody>{category_rows}</tbody></table>
<h2>Low stock (below {report["low_stock_threshold"]})</h2>
<table><thead><tr><th>Category</th><th>Item</th><th>Quantity</th></tr></thead><tbody>{low_stock_rows}</tbody></table>
</body>
</html>
""",
    encoding="utf-8",
)

print("Generated JSON, CSV and HTML reports.", flush=True)
