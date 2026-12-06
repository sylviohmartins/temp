def normalize(value):
    return value.strip().lower()

def process(payload):
    if payload.get("malformed"):
        raise ValueError("INVALID_PAYLOAD")
    return {"state": "ACCEPTED", "key": normalize(payload["id"])}
