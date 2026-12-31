#!/bin/sh
# Builds ../prism.wasm from a pinned commit of Mania Tracker (MIT). Needed only to update Prism: the result is in the
# repository, so building maniawatch takes no Rust. After an update raise analysis.Version, or old scores keep old numbers.
#
#	rustup target add wasm32-unknown-unknown && internal/prism/wasm/build.sh
set -eu
commit=3be1060c26b3d7e9441f0efbf7489bc93a99a961
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git -C "$tmp" init -q
git -C "$tmp" fetch -q --depth 1 --filter=blob:none https://github.com/aleju03/mania-tracker "$commit"
git -C "$tmp" sparse-checkout set algorithms/prism
git -C "$tmp" checkout -q FETCH_HEAD
ws=$tmp/algorithms/prism
mkdir "$ws/crates/maniawatch"
cp -R "$here/Cargo.toml" "$here/src" "$ws/crates/maniawatch/"
RUSTFLAGS="-C strip=symbols --remap-path-prefix=$tmp=/src --remap-path-prefix=$HOME=/home" \
	cargo build -q --offline --release --target wasm32-unknown-unknown --manifest-path "$ws/Cargo.toml" -p maniawatch-prism
cp "$ws/target/wasm32-unknown-unknown/release/maniawatch_prism.wasm" "$here/../prism.wasm"
