/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
export interface CheckinRewardPreviewInput {
  minQuota: number
  maxQuota: number
  thresholdQuota: number
  highTierProbability: number
  pityCount: number
}

export interface CheckinRewardPreview {
  effectiveHighTierProbability: number
  expectedLowQuota: number
  expectedHighQuota: number
  expectedQuota: number
}

/**
 * Computes long-run high-tier hit probability and expected reward per check-in
 * for a two-tier uniform reward model with hard pity.
 */
export function calculateCheckinRewardPreview(
  input: CheckinRewardPreviewInput
): CheckinRewardPreview | null {
  const { minQuota, maxQuota, thresholdQuota, highTierProbability, pityCount } =
    input

  if (
    !Number.isFinite(minQuota) ||
    !Number.isFinite(maxQuota) ||
    !Number.isFinite(thresholdQuota) ||
    !Number.isFinite(highTierProbability) ||
    !Number.isFinite(pityCount)
  ) {
    return null
  }

  if (
    !Number.isInteger(minQuota) ||
    !Number.isInteger(maxQuota) ||
    !Number.isInteger(thresholdQuota) ||
    !Number.isInteger(pityCount)
  ) {
    return null
  }

  if (
    minQuota < 0 ||
    maxQuota <= minQuota ||
    thresholdQuota < minQuota ||
    thresholdQuota >= maxQuota ||
    highTierProbability < 0 ||
    highTierProbability > 100 ||
    pityCount < 0
  ) {
    return null
  }

  const baseRate = highTierProbability / 100
  let effectiveRate: number
  if (pityCount <= 0) {
    effectiveRate = baseRate
  } else if (baseRate <= 0) {
    effectiveRate = 1 / pityCount
  } else if (baseRate >= 1) {
    effectiveRate = 1
  } else {
    const expectedCycleLength =
      (1 - Math.pow(1 - baseRate, pityCount)) / baseRate
    effectiveRate = 1 / expectedCycleLength
  }

  const expectedLowQuota = (minQuota + thresholdQuota) / 2
  const expectedHighQuota = (thresholdQuota + 1 + maxQuota) / 2
  const expectedQuota =
    (1 - effectiveRate) * expectedLowQuota + effectiveRate * expectedHighQuota

  return {
    effectiveHighTierProbability: effectiveRate * 100,
    expectedLowQuota,
    expectedHighQuota,
    expectedQuota,
  }
}
