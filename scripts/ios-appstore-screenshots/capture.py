#!/usr/bin/env python3
"""Captures raw 6.9-inch iOS Simulator screenshots of clipsync in real states."""

import base64
import hashlib
import hmac
import json
import os
import subprocess
import sys
import threading
import time
import urllib.request

from cryptography.hazmat.primitives.ciphers.aead import AESGCM

RELAY = os.environ.get("CLIPSYNC_RELAY", "https://clip.iyazerski.dev")


def b64u(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode()


def sim(sim_id: str, *args: str, extra_env: dict[str, str] | None = None) -> subprocess.CompletedProcess:
    env = {**os.environ, **(extra_env or {})}
    return subprocess.run(["xcrun", "simctl", *args], env=env, check=True, capture_output=True)


def main() -> None:
    if len(sys.argv) < 4:
        print("usage: capture.py <sim-udid> <app-bundle-path> <work-dir>", file=sys.stderr)
        sys.exit(1)

    sim_id, app_path, work_dir = sys.argv[1], sys.argv[2], sys.argv[3]
    os.makedirs(work_dir, exist_ok=True)

    # Boot clean Dark Mode simulator with Apple demo status bar.
    subprocess.run(["xcrun", "simctl", "boot", sim_id], capture_output=True)
    sim(sim_id, "bootstatus", sim_id, "-b")
    sim(sim_id, "ui", sim_id, "appearance", "dark")
    sim(
        sim_id,
        "status_bar",
        sim_id,
        "override",
        "--time", "9:41",
        "--dataNetwork", "wifi",
        "--wifiMode", "active",
        "--wifiBars", "3",
        "--cellularMode", "active",
        "--cellularBars", "4",
        "--batteryState", "discharging",
        "--batteryLevel", "100",
    )

    # Capture Home Screen backdrop for the Control Center frame.
    sim(sim_id, "io", sim_id, "screenshot", os.path.join(work_dir, "raw-homescreen.png"))

    # Fresh install for Unpaired screen.
    subprocess.run(["xcrun", "simctl", "uninstall", sim_id, "dev.iyazerski.clipsync"], capture_output=True)
    sim(sim_id, "install", sim_id, app_path)
    sim(sim_id, "launch", sim_id, "dev.iyazerski.clipsync")
    time.sleep(2.5)
    sim(sim_id, "io", sim_id, "screenshot", os.path.join(work_dir, "raw-unpaired.png"))
    sim(sim_id, "terminate", sim_id, "dev.iyazerski.clipsync")

    # Connect three ephemeral demo peers to an isolated random room on the relay.
    raw_secret = os.urandom(32)
    secret = b64u(raw_secret)
    token = b64u(hmac.new(raw_secret, b"clipsync/token", hashlib.sha256).digest())
    prof_key = hmac.new(raw_secret, b"clipsync/profile", hashlib.sha256).digest()

    def seal_profile(dev_id: str, name: str, kind: str) -> str:
        nonce = os.urandom(12)
        plain = json.dumps({"name": name, "kind": kind}).encode()
        ct = AESGCM(prof_key).encrypt(nonce, plain, dev_id.encode())
        return b64u(bytes([1]) + nonce + ct)

    peers = [
        (b64u(os.urandom(12)), "MacBook Air", "mac"),
        (b64u(os.urandom(12)), "Office PC", "windows"),
        (b64u(os.urandom(12)), "Pixel 9", "android"),
    ]

    stop_ev = threading.Event()
    conns: list = []

    def run_peer(dev_id: str, name: str, kind: str) -> None:
        req = urllib.request.Request(
            f"{RELAY}/events",
            headers={
                "Authorization": f"Bearer {token}",
                "X-Clipsync-Device": dev_id,
                "X-Clipsync-Profile": seal_profile(dev_id, name, kind),
                "Accept": "text/event-stream",
            },
        )
        try:
            resp = urllib.request.urlopen(req, timeout=30)
            conns.append(resp)
            while not stop_ev.is_set():
                if not resp.readline():
                    break
        except Exception:
            pass

    for peer in peers:
        threading.Thread(target=run_peer, args=peer, daemon=True).start()
    time.sleep(2.0)

    try:
        # Paired screen.
        pair_url = f"clipsync://pair?relay={RELAY}&secret={secret}"
        sim(
            sim_id,
            "launch",
            sim_id,
            "dev.iyazerski.clipsync",
            extra_env={"SIMCTL_CHILD_CLIPSYNC_DEMO_URL": pair_url},
        )
        time.sleep(5.5)
        sim(sim_id, "io", sim_id, "screenshot", os.path.join(work_dir, "raw-paired.png"))
        sim(sim_id, "terminate", sim_id, "dev.iyazerski.clipsync")

        # Conflict sheet over paired screen.
        sim(
            sim_id,
            "launch",
            sim_id,
            "dev.iyazerski.clipsync",
            extra_env={"SIMCTL_CHILD_CLIPSYNC_DEMO_CONFLICT": "1"},
        )
        time.sleep(3.5)
        sim(sim_id, "io", sim_id, "screenshot", os.path.join(work_dir, "raw-conflict.png"))
    finally:
        stop_ev.set()
        for conn in conns:
            try:
                conn.close()
            except Exception:
                pass
        for dev_id, _, _ in peers:
            try:
                req = urllib.request.Request(
                    f"{RELAY}/device",
                    method="DELETE",
                    headers={"Authorization": f"Bearer {token}", "X-Clipsync-Device": dev_id},
                )
                urllib.request.urlopen(req, timeout=5).read()
            except Exception:
                pass


if __name__ == "__main__":
    main()
