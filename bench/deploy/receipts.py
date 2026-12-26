"""Fixture generation and offline reconciliation for a rolling database update."""

from pathlib import Path

COMPONENTS = {
    "sqlite": "cli,web_api,database_sqlite",
    "postgres": "cli,web_api,database_postgres,docker",
}

# The driver sends a POST on every fifth fast request, including the warmup.
PLAN = "warm:5:50:50:0,deploy:175:50:50:0"


def migration(run, shop, name, up, down):
    run("forj", "make:migration", name, "--no-open", cwd=shop)
    (path,) = (shop / "migrations/app/default").glob(f"*_{name}.go")
    source = path.read_text()
    if source.count("// New table") != 2 or "// Down reverses" not in source:
        raise RuntimeError("unexpected migration scaffold")
    head, tail = source.split("// Down reverses")
    path.write_text(
        head.split("// New table")[0]
        + up
        + "\n}\n\n// Down reverses"
        + tail.split("// New table")[0]
        + down
        + "\n}\n"
    )
    run("gofmt", "-w", path)


def initialize(run, shop, controller, project):
    template = Path(__file__).with_name("receipts.go.tmpl").read_text()
    controller.write_text(template.replace("MODULE/", f"example.com/{project}/"))
    migration(
        run,
        shop,
        "create_receipts",
        's.CreateTable("receipts", schema.ID("id"), schema.Text("request_id").Unique(), schema.Text("payload"))',
        's.DropTable("receipts")',
    )


def expand(run, shop):
    migration(
        run,
        shop,
        "add_note",
        's.AddColumn("receipts", schema.Text("note").Nullable())',
        's.DropColumn("receipts", "note")',
    )


def expected_ids():
    """Keep the same lane, second and offset as the Go traffic driver."""
    ids = set()
    cursor = 0
    for stage in PLAN.split(","):
        _, seconds, rate, *_ = stage.split(":")
        for second in range(cursor, cursor + int(seconds)):
            for index in range(int(rate)):
                if (index + second) % 5 == 0:
                    ids.add(f"0-{second}-{index}")
        cursor += int(seconds)
    return ids


def reconcile(ids):
    expected, actual = expected_ids(), set(ids)
    return {
        "expected": len(expected),
        "received": len(ids),
        "missing": sorted(expected - actual),
        "unexpected": sorted(actual - expected),
        "duplicates": len(ids) - len(actual),
    }


def verified(records):
    count = len(expected_ids())
    return all(
        records[phase]
        == {"expected": count, "received": count, "missing": [], "unexpected": [], "duplicates": 0}
        for phase in ("deployed", "recreated")
    )
