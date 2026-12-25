# Benchmark experiments

[origin-read.patch](origin-read.patch) yields before reading an upstream reply when more than two requests per Go processor are pending. It preserves the standard parser, dialer, DNS cache and dial deadlines. The [four-proxy comparison](../records/tls-api-origin-read/comparison.md) used two five-second trials in opposite proxy orders. Mixed API throughput fell 8.0%, and HTTPS p99 latency rose 34.9%. The patch remains available for reproduction and is not applied to the image.

Apply it from the repository root, then repeat the comparison on your Linux Docker host.

```sh
git apply --unidiff-zero bench/experiments/origin-read.patch
./bench/run --host docker@lab --compare bench/records/tls-api-crossover
```

Reverse the experiment after recording the result.

```sh
git apply --reverse --unidiff-zero bench/experiments/origin-read.patch
```
