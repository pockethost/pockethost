PocketHost runs in 30 regions now, and you pick yours when you create an instance.

![The Region picker on the new-instance form, with Los Angeles selected as fastest and a world map of regions colored by latency](region-picker.png)

For most of PocketHost's life, every instance lived in San Francisco. That was fine if you and your users were on the West Coast, and less fine from Sydney or Mumbai, where every request crossed an ocean and came back. Over the last few weeks we've been adding edges, and today there are 30 regions across North America, South America, Europe, Africa, Asia and Oceania. Until now you could only reach most of them through the API, so I put a picker on the new-instance form.

### It finds the fastest one for you

I didn't want you to have to guess which region is closest to you, because the closest city on a map isn't always the closest one on the network. So the picker pings every region from your browser, keeps a running average of the last 10 pings for each one, and selects the fastest. From my desk in Los Angeles, LA wins at about 70 ms and London comes in around 200.

My first version pinged each region a few times and called it done, and it was jumpy. One slow ping could hand the win to the wrong city. Averaging fixed that, and now the numbers keep updating the whole time you're on the page. The fastest pick only changes when another region is clearly faster, so it doesn't flip back and forth between San Francisco and Silicon Valley.

Below the picker there's a map with every region on it, colored by how far it is from you: green under 80 ms, yellow under 200, red above that. Hover a marker to see its latency, or click it to pick that region.

### Pick for your users, not for you

The picker measures from where you're sitting. If you're building in California for customers in Germany, pick Frankfurt, because your users are the ones making requests all day.

Your instance keeps its usual address in every region, `https://<name>.pockethost.io`, and custom domains work the same way. The region shows next to each instance in the dashboard. Moving an existing instance to another region isn't in the dashboard yet, so this is for new instances.

If you create instances through an agent, the [MCP server](/docs/mcp) takes a region code too, like `fra` for Frankfurt or `nrt` for Tokyo.

The homepage has the same live map, so you can see your own numbers before you sign up. The full list is in the [Regions docs](/docs/regions). If the region you need isn't there, come tell us on [Discord](https://discord.gg/nVTxCMEcGT).
