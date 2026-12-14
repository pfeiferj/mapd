# Mapd v2.x
This branch contains the docs and code for v2.x of mapd. v2.x is incompatible
with v1.x. v1.x can be found [here](https://github.com/pfeiferj/mapd/tree/v1.x).

Mapd is a component for use in forks of comma.ai's
[openpilot](https://github.com/commaai/openpilot). It uses openstreetmap data to
provide speed limit and curve speed adjustments to the openpilot fork.

## openpilot fork integration
openpilot fork integration is described in
[docs/integration.md](./docs/integration.md).

## Replay openpilot logs

```sh
./mapd replay /path/to/segment/qlog.zst
./mapd replay --mode both /data/media/0/realdata/000001a3--c20ba54385--*
./mapd replay --mode recomputed --log qlog /path/to/exported-route
```

Pass one drive at a time. Replay accepts individual files, device segment
folders (`<route>--0`, `<route>--1`, …), or a directory containing those
folders or numbered export folders (`0/`, `1/`, …). Recognized segments play
in numeric order; standalone files play in argument order. Directory lookup
prefers `rlog` per segment and falls back to `qlog`. Use `--log rlog` or
`--log qlog` to restrict lookup. Zstandard, legacy bzip2 and raw Cap’n Proto
streams are supported. See openpilot’s [logger](https://github.com/commaai/openpilot/blob/master/openpilot/system/loggerd/logger.cc)
and [log reader](https://github.com/commaai/openpilot/blob/master/openpilot/tools/lib/logreader.py).

`--mode recorded` (default) shows logged mapd output, or a GPS trail when
no mapd position was recorded. `recomputed` runs current mapd logic against
logged inputs, and `both` compares them side by side. Replay does not publish
to openpilot or execute recorded configuration commands. It uses local settings,
local offline tiles and current wall time for conditional road rules. Missing
tiles, sparse qlog inputs or differences in settings can change the results.

Use **← / →** to skip back / forward 10 seconds and **↓ / ↑** to skip
back / forward one minute, even while paused. Press **Space** to pause/resume, **+** or **-** to change speed (0.25–8×),
and **q** to exit. The final frame stays visible until you quit.

## Disclaimers and Acknowledgements
* "openpilot" and "msgq" are trademarks of comma.ai. mapd is in no way affiliated with
  comma.ai, openpilot, or msgq.

* The capnp definitions in the cereal package are modifications of the
  definitions in the cereal module in
  [openpilot](https://github.com/commaai/openpilot/tree/master/cereal). openpilot
  is released under the MIT license.

* Many of the ideas in this code were built by referencing the
  [move-fast implementation](https://github.com/move-fast/openpilot/tree/b170d1bc123a0cf2b872050fbd5e2eecd1b23e22/selfdrive/mapd/lib)
  of an openpilot map daemon. The move-fast implementation was released under the
  MIT license.

* Other ideas in this implementation came from the wider openpilot fork
  community. Some notable mentions are:
    * [sunnypilot](https://github.com/sunnypilot/sunnypilot)
    * [frogpilot](https://github.com/FrogAi/FrogPilot)
    * [dragonpilot](https://github.com/dragonpilot/dragonpilot)
