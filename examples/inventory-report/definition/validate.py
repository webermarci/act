from common import read_inventory, read_json, write_json

config = read_json("input/configure-report/config.json")
rows = read_inventory("input/check-input/inventory.csv")
selected = set(config["categories"])
threshold = config["low_stock_threshold"]

low_stock = [
    row for row in rows if row["category"] in selected and row["quantity"] < threshold
]

write_json(
    "output/validation.json",
    {
        "low_stock_threshold": threshold,
        "low_stock_items": low_stock,
    },
)
write_json("metadata.json", {"low_stock_items": len(low_stock)})
print(f"Found {len(low_stock)} low-stock rows.", flush=True)
