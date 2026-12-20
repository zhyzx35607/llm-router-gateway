#!/usr/bin/env python3
"""Exercise dashboard route tryout behavior using the connection-check fixtures."""

from smoke_connection_check import main


if __name__ == "__main__":
    raise SystemExit(main("Gateway route tryout", "GATEWAY_ROUTE_TRYOUT_ARTIFACT_DIR"))
