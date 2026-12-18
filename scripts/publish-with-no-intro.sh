#!/usr/bin/env bash
# Both jobs construct the same ordered selection from the caller's controls.
set -euo pipefail
args=()
select_catalog() {
  if [ "$2" = true ]; then
    args+=(--catalog "$1")
  else
    args+=(--pause-catalog "$1")
  fi
}
select_catalog no-intro/snes/standard "$SNES_ENABLED"
select_catalog no-intro/gb/standard "$GB_ENABLED"
select_catalog no-intro/gbc/standard "$GBC_ENABLED"
select_catalog no-intro/gba/standard "$GBA_ENABLED"
select_catalog no-intro/genesis/standard "$GENESIS_ENABLED"
select_catalog no-intro/n64/standard "$N64_ENABLED"
select_catalog no-intro/nes/standard "$NES_ENABLED"
select_catalog no-intro/sms/standard "$SMS_ENABLED"
select_catalog no-intro/gg/standard "$GG_ENABLED"
select_catalog no-intro/tg16/standard "$TG16_ENABLED"
select_catalog no-intro/32x/standard "$SEGA32X_ENABLED"
select_catalog no-intro/nds/standard "$NDS_ENABLED"
select_catalog no-intro/3ds/standard "$N3DS_ENABLED"
exec ./bin/publisher "$@" "${args[@]}"
