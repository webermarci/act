import time
from pathlib import Path

from common import read_inventory, read_json, write_json

rows = read_inventory("input/check-input/inventory.csv")
categories = sorted({row["category"] for row in rows})
request_dir = Path("interactions/categories")
request_dir.mkdir(parents=True, exist_ok=True)

write_json(
    request_dir / "request.json",
    {
        "title": "Select inventory categories",
        "description": "Choose the categories to include in the report.",
        "schema": {
            "type": "array",
            "items": {"type": "string", "enum": categories},
            "minItems": 1,
            "uniqueItems": True,
        },
    },
)

print("Waiting for category selection.", flush=True)
response = request_dir / "response.json"
while not response.is_file():
    time.sleep(0.25)

selected = read_json(response)
if (
    not isinstance(selected, list)
    or not selected
    or any(not isinstance(item, str) or item not in categories for item in selected)
    or len(set(selected)) != len(selected)
):
    raise ValueError("Invalid category selection")

config = read_json("input/task/input.json")
config["categories"] = selected
write_json("output/config.json", config)
print(f"Selected {len(selected)} categories.", flush=True)
