You can pick a region when you create an instance now. There are 30 of them.

![The Region picker on the new-instance form, with Los Angeles selected as fastest and a world map of regions colored by latency](region-picker.png)

For a long time every PocketHost instance ran in San Francisco. We've been adding edges over the last few weeks, and you could already reach them through the API, but the dashboard didn't give you a way to choose one. So I added a picker to the new-instance form.

It pings every region from your browser and picks the fastest one for you. My first try at this was pretty jumpy. It pinged each region a few times and took the best number, and one lucky ping could make a city look closer than it really is. So now it keeps pinging the whole time the form is open, averages the last 10 pings for each region, and only switches its pick when another region is clearly faster. There's a map under it too, green for close, yellow for farther and red for far away, and you can click a dot to pick that region.

Keep in mind it measures from where you are, not where your users are. If you're in California and your customers are in Germany, you probably want Frankfurt.

Your instance keeps the same `https://<name>.pockethost.io` address in every region, and custom domains work the same way. You can't move an existing instance to another region from the dashboard yet, so this is for new instances for now. If you create instances through the [MCP server](/docs/mcp), it takes a region code too, like `fra` or `nrt`.

The full list is in the [Regions docs](/docs/regions). If there's a region you want that isn't on it, let me know on [Discord](https://discord.gg/nVTxCMEcGT).
