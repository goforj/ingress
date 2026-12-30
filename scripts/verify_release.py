#!/usr/bin/env python3
"""Forward calls that still use the v0.2.0 verifier path."""

import os
import sys
from pathlib import Path

if __name__ == "__main__":
    command = Path(__file__).resolve().with_name("verify-release")
    os.execv(command, [str(command), *sys.argv[1:]])
