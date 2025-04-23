// Copyright 2025 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Import base MUI components and props types
import MuiAccordion, { AccordionProps } from '@mui/material/Accordion';
import MuiAccordionDetails from '@mui/material/AccordionDetails';
import MuiAccordionSummary, {
  AccordionSummaryProps,
  accordionSummaryClasses,
} from '@mui/material/AccordionSummary';
import Divider from '@mui/material/Divider';
import IconButton from '@mui/material/IconButton';
import Link from '@mui/material/Link';
import Paper from '@mui/material/Paper';
import Tab from '@mui/material/Tab';
import Tabs from '@mui/material/Tabs';
import Toolbar from '@mui/material/Toolbar';
import Typography from '@mui/material/Typography';
import { styled } from '@mui/material/styles';

// Base IconButton style
export const StyledIconButton = styled(IconButton)(() => ({
  color: 'var(--gm3-color-on-surface-variant)',
})) as typeof IconButton;

export const StyledVerticalDivider = styled(Divider)(() => ({
  borderColor: 'var(--gm3-color-outline-variant)',
})) as typeof Divider;

export const StyledAppBarText = styled(Typography)(() => ({
  fontWeight: 500,
  fontSize: '22px',
  lineHeight: '28px',
  color: 'var(--gm3-color-on-surface-variant)',
})) as typeof Typography;

export const StyledAppBarLink = styled(Link)(() => ({
  fontWeight: 500,
  fontSize: '22px',
  lineHeight: '28px',
  color: 'var(--gm3-color-on-surface-variant)',
})) as typeof Link;

export const StyledToolbar = styled(Toolbar)(({ theme }) => ({
  minHeight: '64px',
  paddingLeft: theme.spacing(3),
  paddingRight: theme.spacing(3),
})) as typeof Toolbar;

/**
 * StyledCard: A general purpose container based on Paper/Card.
 * Uses surface background, outline border, and standard padding/radius.
 */
export const StyledCard = styled(Paper)({
  // Using Paper as base, provides elevation control (set to 0)
  padding: '24px',
  background: 'var(--gm3-color-surface)',
  border: '1px solid var(--gm3-color-outline-variant)',
  borderRadius: '8px',
  boxShadow: 'none', // Explicitly remove MUI Paper elevation shadow
  // Add other base styles if needed, e.g., display: 'flex', flexDirection: 'column' depending on common usage
}) as typeof Paper;

/**
 * StyledTabs: Wrapper for MUI Tabs. Applies bottom border.
 */
export const StyledTabs = styled(Tabs)({
  minHeight: '32px', // From Figma Tab height
  borderBottom: '1px solid var(--gm3-color-outline-variant)',
  '& .MuiTabs-indicator': {
    height: '3px',
    backgroundColor: 'var(--gm3-color-primary)',
  },
}) as typeof Tabs;

/**
 * StyledTab: Wrapper for MUI Tab. Applies font styles and colors.
 */
export const StyledTab = styled(Tab)({
  minHeight: '32px', // From Figma Tab height
  padding: '0px 12px', // Adjust padding for spacing (gap was 24px, use padding)
  textTransform: 'none', // Prevent uppercase default
  fontFamily: 'var(--gm3-font-family-robot)',
  fontSize: '16px',
  fontWeight: 500,
  lineHeight: '20px',
  letterSpacing: '0.25px',
  color: 'var(--gm3-color-on-surface-variant)', // Default (unselected) color
  '&.Mui-selected': {
    color: 'var(--gm3-color-primary)', // Selected color
  },
  '&.Mui-focusVisible': {
    backgroundColor: 'rgba(26, 115, 232, 0.1)', // Example focus style (adjust color)
  },
}) as typeof Tab;

/**
 * StyledAccordion: Base Accordion container using MUI example pattern.
 */
export const StyledAccordion = styled((props: AccordionProps) => (
  <MuiAccordion disableGutters elevation={0} {...props} />
))({
  background: 'var(--gm3-color-surface)',
  border: '1px solid var(--gm3-color-outline-variant)',
  borderRadius: '8px',
  boxShadow: 'none',

  '&::before': {
    // Remove MUI's default top border pseudo-element
    display: 'none',
  },
  '&.Mui-expanded': {
    // Ensure radius is applied correctly when collapsed/expanded
    margin: 0, // Reset default expanded margin
  },
  '& .MuiCollapse-root': {
    // Apply radius to the details container when expanded
    borderBottomLeftRadius: '8px',
    borderBottomRightRadius: '8px',
  },
});

/**
 * StyledAccordionSummary: Accordion header area using MUI example pattern.
 */
export const StyledAccordionSummary = styled((props: AccordionSummaryProps) => (
  // Do NOT set expandIcon here if you want to pass it dynamically like we are
  <MuiAccordionSummary {...props} />
))({
  // Apply styles using object syntax
  minHeight: '28px',
  padding: '16px', // Match Card padding? Or adjust as needed
  color: 'var(--gm3-color-on-surface-strong)', // Title color from Figma

  // Target expand icon passed via props
  [`& .${accordionSummaryClasses.expandIconWrapper} .MuiSvgIcon-root`]: {
    color: 'var(--gm3-color-on-surface-variant)', // Icon color
  },
  // Example rotation from MUI docs (if needed, otherwise remove)
  // [`& .${accordionSummaryClasses.expandIconWrapper}.${accordionSummaryClasses.expanded}`]: {
  //   transform: 'rotate(90deg)',
  // },

  // Target content slot
  [`& .${accordionSummaryClasses.content}`]: {
    margin: '0px', // Adjust default margin if needed
    // marginLeft: theme.spacing(1), // Spacing from MUI example, adjust if needed
  },

  // Apply radius when collapsed
  borderTopLeftRadius: '8px',
  borderTopRightRadius: '8px',
  // Remove bottom radius when expanded (will be handled by Details or Accordion border)
  '&.Mui-expanded': {
    minHeight: '28px',
    borderBottomLeftRadius: 0,
    borderBottomRightRadius: 0,
  },
});

/**
 * StyledAccordionDetails: Accordion content area.
 * Simpler pattern seems okay here based on MUI example and previous tests.
 */
export const StyledAccordionDetails = styled(MuiAccordionDetails)({
  // theme param removed
  padding: '16px', // Adjust padding as needed
  // borderTop: '1px solid var(--gm3-color-outline-variant)', // Optional top border from MUI example
}) as typeof MuiAccordionDetails; // Keep assertion consistent if preferred
