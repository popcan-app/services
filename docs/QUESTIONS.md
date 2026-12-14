# Questions

1. **Should `vending-app` stay in the default build matrix alongside `play-services-core`?**
   - *Recommended answer:* Yes — keeping both `gms` (`com.google.android.gms`) and `vending` (`com.android.vending`) aligned from the same `microg/GmsCore` tag preserves Play billing/licensing/install referrer stubs when apps check both packages.
