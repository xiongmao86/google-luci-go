# explanation
 * taken inspritation from android test hub.
 * the left column is the identifier of the test variant branch, including the test ID (omitted) and variant definition.
 * the top row are the key commits in the source tree from latest to oldest.
   * key commits are the commits that is a start point or end point of a change point analysis segment.
   * timestamps are the timestamp of the commits. It helps users understand when a transition happens, also can help them know roughly when was the test last ran.
 * each row consisted of two halfs.
   * bottom half are the changepoint segments.
     * segments span though the start commit position to the end commit position.
     * segments are labeled with unexpected/flaky/expected verdict counts.
     * hover on the segments reveals more detailed stats of the segment.
   * top half are the 99% confidence interval of the changepoint
     * span though the upper bound commit posistion to the lower bound.
     * hover on it reveals more details, including a link to the blamelist.
 * clicking on the segment brings up the details view.
   * similar to the test history view details overlay with some additional infomation on the left.
   * allow users to view the details of the verdicts with a blamelist.
   * segments help user align the commit position in the overlay with the commit position in the table.
   * allow users to scroll past the upper/lower bound commit positions in case culprit are not in the range.

# open questions:
 * where to put the view?
   * currently as a standalone page, and the details as an overlay.
   * can put in a search page, but the table requires a branch to be selected (otherwise we can't align by commit position)
     * can embed the graphs in the search page, but might be too clunky.
     * can embed the graphs in the search page as an overlay, but then the details need to move to another place.
 
 * color scale?
   * in the mock, anything with a failure is marked as red. But this is unhelpful when the test variant is transitioning from selfdom fail to always fail.
   * might be better to use a color scale.
   * but changepoint bars alone might be enough.

 * expand the details in the table
   * allow users to show all the commits (with at least one associated verdict) in the table rather than just the key commit.

* segments
 * the rate at which the fist result fialure
 * the rate at which the fiust result faiures, 
 * in theroy we may have segments with no change in verdict failure patterns.


 * we need another page for most recent regression
 * maybe we don't want to expand the test in the search page.
 * simply segments transition vs aligning segments by commit position in a table
 * 

 * regression page:
   * filter to regression ranges to sheriff builders

 * which user journey to arrive at various pages. (and make design dicisions around it)

 * flow example:
   * get a bug because a test is falky.
   * want to find why the test is flaky.
   * go to a cluster page.
   * for a lot of clusters tests are flkay, therefore blamelist is large. users are directed to skia to look at the spikes after a CL is merged.

# sorting
 * show regression on something
 * show regression on the first class citizen

# table
 * make the test search page a table to better align items

