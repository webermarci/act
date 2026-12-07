from collections import defaultdict

from common import read_inventory, read_json, write_json

config = read_json("input/configure-report/config.json")
rows = read_inventory("input/check-input/inventory.csv")
selected = set(config["categories"])
quantities = defaultdict(int)

for row in rows:
    if row["category"] in selected:
        quantities[row["category"]] += row["quantity"]

categories = [
    {"category": name, "quantity": quantity}
    for name, quantity in quantities.items()
    if quantity or config["include_empty"]
]

if config["sort_by"] == "quantity":
    categories.sort(key=lambda row: (-row["quantity"], row["category"]))
else:
    categories.sort(key=lambda row: row["category"])

report = {
    "title": config["title"],
    "categories": categories,
    "total_quantity": sum(row["quantity"] for row in categories),
}

write_json("output/summary.json", report)
write_json(
    "metadata.json",
    {
        "processed_rows": len(rows),
        "categories": len(categories),
        "total_quantity": report["total_quantity"],
    },
)
print(f"Summarized {report['total_quantity']} units.", flush=True)
