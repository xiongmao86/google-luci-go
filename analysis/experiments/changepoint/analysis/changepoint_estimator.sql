

CREATE OR REPLACE FUNCTION experiments.changepointAnalysis(verdicts ARRAY<STRUCT<unexpected_count FLOAT64, total_count FLOAT64>>)
RETURNS ARRAY<STRUCT<start_index INT64, end_index INT64, unexpected_count INT64, total_count INT64, unexpected_rate FLOAT64>>
LANGUAGE js
AS r"""
function Entropy(unexpectedCount, flakyCount, totalCount) {
  let result = 0.0;
  let passRate = (totalCount - unexpectedCount - flakyCount) / totalCount;
  if (passRate > 0.0) {
    result -= passRate * Math.log2(passRate);
  }
  let flakyRate = flakyCount / totalCount;
  if (flakyRate > 0.0) {
    result -= flakyRate * Math.log2(flakyRate);
  }
  let unexpectedRate = unexpectedCount / totalCount;
  if (unexpectedRate > 0.0) {
    result -= unexpectedRate * Math.log2(unexpectedRate);
  }
  return result;
}

function IdentifyChangepoints(verdicts) {
  let length = verdicts.length;
  let totalUnexpected = 0;
  let totalFlaky = 0;
  let totalRuns = 0;
  for (let i = 0; i < verdicts.length; i++) {
    totalFlaky += verdicts[i].flaky_count;
    totalUnexpected += verdicts[i].unexpected_count;
    totalRuns += verdicts[i].total_count;
  }
  let prioriEntropy = Entropy(totalUnexpected, totalFlaky, totalRuns);
  // bestChangepoint represents the index of the best changepoint.
  // The changepoint is said to occur before the corresponding slice
  // element, so that results[:bestChangepoint] and results[bestChangepoint:]
  // represents the two distinct test history series divided by the changepoint.
  let bestChangepoint = 0;
  let bestInformationGain = 0.0;
  let leftUnexpected = 0;
  let leftFlaky = 0;
  let leftRuns = 0;
  for (let i = 1; i < length; i++) {
    leftUnexpected += verdicts[i-1].unexpected_count;
    leftFlaky += verdicts[i-1].flaky_count;
    leftRuns += verdicts[i-1].total_count;

    let rightUnexpected = totalUnexpected - leftUnexpected;
    let rightFlaky = totalFlaky - leftFlaky;
    let rightRuns = totalRuns - leftRuns;

    let conditionalEntropy = (i/length)*Entropy(leftUnexpected, leftFlaky, leftRuns) + ((length-i)/length)*Entropy(rightUnexpected, rightFlaky, rightRuns);

    // There are (length - 1) different commit position thresholds we could use
    // to divide the history.
    let gainAdjustment = Math.log2(length - 1) / totalRuns;

    // Charge a further 6 bits of information for explanations that rely on
    // the failure rate changing, to capture the number of bits to encode
    // the new failure rate.
    gainAdjustment += 6.0 / totalRuns;
    let informationGain = prioriEntropy - conditionalEntropy - gainAdjustment;
    if (informationGain > bestInformationGain) {
      bestChangepoint = i;
      bestInformationGain = informationGain;
    }
  }

  if (bestChangepoint == 0) {
    // No changepoints found.
    return [];
  }
  let changepoints = IdentifyChangepoints(verdicts.slice(0, bestChangepoint));
  changepoints.push(bestChangepoint);
  let rightChangepoints = IdentifyChangepoints(verdicts.slice(bestChangepoint, length));
  for (let i = 0; i < rightChangepoints.length; i++) {
    var changepoint = rightChangepoints[i];
    // Adjust the offset of splitpoints in the right half,
    // from being relative to the start of the right half
    // to being relative to the start of the entire history.
    changepoint += bestChangepoint;
    changepoints.push(changepoint);
  }
  return changepoints;
}
let changepoints = IdentifyChangepoints(verdicts);
changepoints.push(verdicts.length);


let segments = [];
let lastChangepoint = 0;
for (let i = 0; i < changepoints.length; i++) {
  let changepoint = changepoints[i];
  let unexpectedCount = 0;
  let flakyCount = 0;
  let totalCount = 0;
  for (let i = lastChangepoint; i < changepoint; i++) {
    unexpectedCount += verdicts[i].unexpected_count;
    flakyCount += verdicts[i].flaky_count;
    totalCount += verdicts[i].total_count;
  }
  segments.push({
    start_index: lastChangepoint,
    end_index: changepoint - 1,
    unexpected_count: unexpectedCount,
    flaky_count: flakyCount,
    total_count: totalCount,
    unexpected_rate: (unexpectedCount / totalCount),
    flaky_rate: (flakyCount / totalCount),
  });
  lastChangepoint = changepoint;
}
return segments;
""";
