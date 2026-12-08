export const MIN_RESOLUTION_WIDTH = 320;
export const MIN_RESOLUTION_HEIGHT = 180;
export const MAX_RESOLUTION_WIDTH = 3840;
export const MAX_RESOLUTION_HEIGHT = 2160;

function evenFloor(value) {
  return Math.floor(value / 2) * 2;
}

// Convert a CSS display box to bounded backing pixels. The host preserves its
// captured display's aspect ratio and applies the final source-size limit.
export function resolutionRequest(width, height, devicePixelRatio = 1) {
  if (
    !Number.isFinite(width) || width <= 0 ||
    !Number.isFinite(height) || height <= 0 ||
    !Number.isFinite(devicePixelRatio) || devicePixelRatio <= 0
  ) return null;

  const requestedWidth = Math.round(width * devicePixelRatio);
  const requestedHeight = Math.round(height * devicePixelRatio);
  if (!Number.isFinite(requestedWidth) || !Number.isFinite(requestedHeight)) return null;
  const scale = Math.min(
    1,
    MAX_RESOLUTION_WIDTH / requestedWidth,
    MAX_RESOLUTION_HEIGHT / requestedHeight,
  );
  return {
    width: Math.max(MIN_RESOLUTION_WIDTH, evenFloor(requestedWidth * scale)),
    height: Math.max(MIN_RESOLUTION_HEIGHT, evenFloor(requestedHeight * scale)),
  };
}
