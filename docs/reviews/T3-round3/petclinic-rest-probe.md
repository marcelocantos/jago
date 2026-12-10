# PetClinic REST readiness observation

During job 1479 the private foreground JVM logged startup in 336.466 seconds. Its first HTTP probes used a four-second client deadline. While that same JVM was running, I executed the two recipe requests with a longer deadline.

| Request to the frozen health URL | Response | Elapsed |
|---|---:|---:|
| GET with the recipe's Basic credentials | 200 | 8.372846 s |
| GET without credentials | 401 | 2.872249 s |

Both statuses match the recipe. An individual four-second client timeout on this run measures the review probe under load. Subsequent runs allow 60 seconds per HTTP request.
