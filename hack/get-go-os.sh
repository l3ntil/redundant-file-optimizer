#!/bin/sh

case $(uname -s) in
  Linux) echo "linux" ;;
  Darwin) echo "darwin" ;;
esac
