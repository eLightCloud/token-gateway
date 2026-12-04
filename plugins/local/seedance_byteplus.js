// BytePlus ModelArk and the Zapgogo Videos API use the same Dreamina IDs.
// These are the standard Ark model capabilities, keyed by generation. Channel
// aliases for future generations still use the plugin's general video profile.
const BYTEPLUS_STANDARD_VIDEO = {
  "2.0": { resolutions: ["480p", "720p", "1080p", "4k"], minDuration: 4, maxDuration: 15, videoInput: true },
  "2.5": { resolutions: ["480p", "720p", "1080p", "4k"], minDuration: 4, maxDuration: 30, videoInput: true },
};

function bytePlusStandardVideoProfile(model) {
  const version = /^dreamina-seedance-(\d+)-(\d+)-\d{6}$/.exec(model);
  return version && BYTEPLUS_STANDARD_VIDEO[version[1] + "." + version[2]];
}

// ModelArk selects frames over duration. Both the outgoing request and the
// reservation follow that choice, rounding a partial second up for precharge.
function arkVideoBillableSeconds(req, profile) {
  const metadata = req.vendorBody || req.metadata || {};
  if (metadata.frames !== undefined) {
    const frames = Number(metadata.frames);
    const limit = profile.maxDuration || MAX_VIDEO_DURATION_SECONDS;
    if ((typeof metadata.frames !== "number" && typeof metadata.frames !== "string") || !Number.isSafeInteger(frames) || frames < 1 || frames > limit * 24)
      throw new Error("video frame count exceeds the supported duration");
    return Math.ceil(frames / 24);
  }
  // The original native Ark API accepts the supplier's duration field
  // verbatim. Its verified model maximum covers an unmeasurable value.
  if (req.vendorBody && profile.maxDuration && !profile.minDuration) {
    const raw = metadata.duration;
    const measured = typeof raw === "number" || typeof raw === "string" ? Number(raw) : 0;
    if (!Number.isFinite(measured) || measured <= 0) return profile.maxDuration;
    if (measured > profile.maxDuration) throw new Error("video duration exceeds the supported maximum in seconds");
    return measured;
  }
  const duration = videoDurationSeconds(req.vendorBody ? {} : req, metadata, true);
  if (duration === null || duration === -1) {
    if (!profile.maxDuration) throw new Error("provide seconds or frames for a Seedance model with no known duration limit");
    return profile.maxDuration;
  }
  const minimum = profile.minDuration || 1;
  const maximum = profile.maxDuration || MAX_VIDEO_DURATION_SECONDS;
  if (duration < minimum || duration > maximum)
    throw new Error("video duration must be between " + minimum + " and " + maximum + " seconds");
  return duration;
}
