#!/bin/sh

case $(uname -m) in
  x86_64) echo "amd64" ;;
  arm) echo "arm64" ;;
esac
