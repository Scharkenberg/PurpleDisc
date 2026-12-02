// The settings and storage pages' engine state, as PageReads answers it.

using System.Collections.Generic;

namespace PurpleDisc;

internal sealed record SettingsReads(IReadOnlyList<AudioDevice> Devices, string Device, ControlConfig Control, bool Ads, ExplicitContent Explicit);

internal sealed record StorageReads(string Dir, int CacheMb, int CacheAgeDays, MediaCacheStats Cache);